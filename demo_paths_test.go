package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	mqtt "github.com/eclipse/paho.mqtt.golang"
	"os"
	"sync"
	"testing"
	"time"
)

// One non-retained probe per idle path. No retries, rate limited, scoped
// to the existing simulation branch. Never publish on either live TE path.
func TestDemoPaths(t *testing.T) {
	if os.Getenv("SG_DEMO_PATHS") != "readback-once" {
		t.Skip("manual demo check")
	}
	const prefix = "USEPI/SIM/studio-c4b53cc4/"
	signals := allSignals(t)
	catalog := map[string]bool{}
	for _, s := range signals {
		catalog[prefix+s.Path] = true
	}
	connect := func(id string) mqtt.Client {
		c := mqtt.NewClient(mqtt.NewClientOptions().AddBroker("tcp://demo.blue-traktor.com:1883").SetClientID(fmt.Sprintf("%s%x", id, time.Now().UnixNano())).SetAutoReconnect(false).SetConnectTimeout(8 * time.Second))
		if tok := c.Connect(); !tok.WaitTimeout(10*time.Second) || tok.Error() != nil {
			t.Fatal("MQTT", tok.Error())
		}
		return c
	}
	sub := connect("rx")
	defer sub.Disconnect(200)
	pub := connect("tx")
	defer pub.Disconnect(200)
	path := "reports/demo-supply-receipts.jsonl"
	previous := map[string]bool{}
	if os.Getenv("SG_MISSING_ONLY") == "1" {
		src, e := os.Open("reports/demo-supply-receipts.jsonl")
		if e != nil {
			t.Fatal(e)
		}
		defer src.Close()
		scan := bufio.NewScanner(src)
		for scan.Scan() {
			var row struct{ Topic string }
			if json.Unmarshal(scan.Bytes(), &row) != nil || !catalog[row.Topic] {
				t.Fatal("bad receipt")
			}
			previous[row.Topic] = true
		}
		if e := scan.Err(); e != nil {
			t.Fatal(e)
		}
		path = "reports/demo-supply-extra.jsonl"
	}
	f, e := os.OpenFile(path, os.O_EXCL|os.O_CREATE|os.O_WRONLY, 0600)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	var mu sync.Mutex
	seen := previous
	prior := len(seen)
	t.Logf("prior receipts=%d", prior)
	expected := map[string][32]byte{}
	modes := map[string]string{}
	buf := bufio.NewWriterSize(f, 2<<20)
	defer func() {
		mu.Lock()
		defer mu.Unlock()
		if err := buf.Flush(); err != nil {
			t.Error(err)
		}
	}()
	enc := json.NewEncoder(buf)
	tok := sub.Subscribe(prefix+"#", 0, func(_ mqtt.Client, m mqtt.Message) {
		k := m.Topic()
		if !catalog[k] || m.Retained() {
			return
		}
		mu.Lock()
		defer mu.Unlock()
		if seen[k] {
			return
		}
		var a []struct {
			Value json.RawMessage `json:"value"`
			TS    string          `json:"sourceTimestamp"`
		}
		if json.Unmarshal(m.Payload(), &a) != nil || len(a) == 0 || len(a[0].Value) == 0 {
			return
		}
		ts := a[0].TS
		if ts == "" && len(a) > 1 {
			json.Unmarshal(a[1].Value, &ts)
		}
		when, err := time.Parse(time.RFC3339Nano, ts)
		if err != nil || time.Since(when) > 15*time.Second || time.Until(when) > time.Second {
			return
		}
		sum := sha256.Sum256(m.Payload())
		kind := "live"
		if want, ok := expected[k]; ok {
			if want != sum {
				return
			}
			kind = "probe"
		}
		if enc.Encode(map[string]any{"topic": k, "sourceTimestamp": ts, "received": stamp(time.Now()), "kind": kind, "mode": modes[k], "sha256": fmt.Sprintf("%x", sum)}) == nil {
			seen[k] = true
		}
	})
	if !tok.WaitTimeout(10*time.Second) || tok.Error() != nil {
		t.Fatal("subscription", tok.Error())
	}
	time.Sleep(3 * time.Second)
	cycle := []string{"normal", "load", "drift", "eco", "pulse", "surge", "thermal", "unstable", "vibration"}
	start := time.Now()
	for _, s := range signals {
		k := prefix + s.Path
		if s.Path == "HTS-001/TE-101/temperature" || s.Path == "HTS-001/TE-102/temperature" {
			continue
		}
		if !sub.IsConnectionOpen() || !pub.IsConnectionOpen() {
			t.Fatal("connection interrupted")
		}
		mu.Lock()
		if seen[k] {
			mu.Unlock()
			continue
		}
		now := time.Now()
		dt := now.Sub(start)
		mode := cycle[int(dt/time.Second)%len(cycle)]
		b := s.packet(stamp(now), dt.Seconds(), mode)
		expected[k] = sha256.Sum256(b)
		modes[k] = mode
		mu.Unlock()
		tok = pub.Publish(k, 0, false, b)
		if !tok.WaitTimeout(4*time.Second) || tok.Error() != nil {
			t.Fatal("publish", tok.Error())
		}
		time.Sleep(45 * time.Millisecond)
	}
	for i := 0; i < 200; i++ {
		mu.Lock()
		n := len(seen)
		mu.Unlock()
		if n == len(catalog) {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	mu.Lock()
	defer mu.Unlock()
	t.Logf("unique=%d expected=%d published=%d elapsed=%v", len(seen), len(catalog), len(expected), time.Since(start))
	if len(seen) != len(catalog) {
		t.Fail()
	}
}
