package main

import (
	"encoding/json"
	"fmt"
	mqtt "github.com/eclipse/paho.mqtt.golang"
	mochi "github.com/mochi-mqtt/server/v2"
	"github.com/mochi-mqtt/server/v2/hooks/auth"
	"github.com/mochi-mqtt/server/v2/listeners"
	"os"
	"strings"
	"testing"
	"time"
)

func TestCatalog(t *testing.T) {
	seen := map[string]Signal{}
	n := 0
	for _, m := range models {
		if len(m.Signals) == 0 {
			t.Fatal(m.ID)
		}
		for _, s := range m.Signals {
			if prior, ok := seen[s.Path]; ok && prior != s || strings.ContainsAny(s.Path, "+#") {
				t.Fatal(s.Path)
			}
			seen[s.Path] = s
			if m.Linked {
				n++
			}
			for _, mode := range []string{"normal", "load", "drift"} {
				tcpEncode := s.buildEncoder(mode, true)
				for i := 0; i < 10; i++ {
					var a []Node
					ts := stamp(time.Now())
					encoded := s.encoder(mode)(ts, float64(i))
					if string(encoded) != string(tcpEncode(ts, float64(i))) || string(encoded) != string(s.packet(ts, float64(i), mode)) {
						t.Fatal("encoding mismatch", s.Key)
					}
					if s.IRI != "" {
						var v []map[string]any
						if json.Unmarshal(encoded, &v) != nil || len(v) != 2 || v[0]["@id"] != s.IRI || v[0]["sourceTimestamp"] != ts || v[0]["isSimulation"] != true ||
							v[1]["@id"] != "timestamp" || v[1]["@type"] != "value" || v[1]["value"] != ts {
							t.Fatal(s)
						}
						switch s.Kind {
						case "number":
							_ = v[0]["value"].(float64)
						case "boolean":
							_ = v[0]["value"].(bool)
						case "string":
							_ = v[0]["value"].(string)
						case "json":
							_ = v[0]["value"].(map[string]any)
						case "series":
							_ = v[0]["value"].([]any)
						default:
							t.Fatal(s.Kind)
						}
						continue
					}
					if json.Unmarshal(encoded, &a) != nil || len(a) < 3 || a[0].ID != s.Key {
						t.Fatal(s)
					}
					v := a[0].Value
					switch s.Kind {
					case "number":
						x, ok := v.(float64)
						if !ok || s.Unit == "%" && (x < 0 || x > 100) {
							t.Fatal(s)
						}
					case "string":
						if _, ok := v.(string); !ok {
							t.Fatal(s)
						}
					case "boolean":
						if _, ok := v.(bool); !ok {
							t.Fatal(s)
						}
					default:
						t.Fatal(s)
					}
				}
			}
		}
	}
	t.Log(len(models), len(seen), n)
	if len(models) != 1455 || len(seen) != 2117 || n != 3678 {
		t.Fatal("coverage")
	}
}
func TestGuard(t *testing.T) {
	c := Config{IDs: []string{models[0].ID}, Period: 9, Mode: "normal", Prefix: "USEPI/SIM/test"}
	if _, e := selectSignals(c); e == nil {
		t.Fatal("period")
	}
	c.Period = 10
	c.Prefix = "USEPI/live"
	if _, e := selectSignals(c); e == nil {
		t.Fatal("prefix")
	}
}
func TestLocal(t *testing.T) {
	caps := mochi.NewDefaultServerCapabilities()
	if os.Getenv("SG_SCALE") == "yes" {
		caps.MaximumClientWritesPending = 65536
	}
	server := mochi.New(&mochi.Options{Capabilities: caps})
	defer server.Close()
	server.AddHook(new(auth.AllowHook), nil)
	l := listeners.NewTCP(listeners.Config{ID: "test", Address: "127.0.0.1:0"})
	if err := server.AddListener(l); err != nil {
		t.Fatal(err)
	}
	go server.Serve()
	verify(t, "tcp://"+l.Address(), 10, 200, 8)
	if os.Getenv("SG_SCALE") == "yes" {
		verify(t, "tcp://"+l.Address(), 10, 20, -1)
		verify(t, "tcp://"+l.Address(), 10, 20, 0)
		verify(t, "tcp://"+l.Address(), 50, 20, 0)
	}
}
func TestRemote(t *testing.T) {
	if os.Getenv("SG_VERIFY") != "yes" {
		t.Skip("explicit remote smoke")
	}
	verify(t, "tcp://demo.blue-traktor.com:1883", 10, 8, 2)
}
func verify(t *testing.T, broker string, period, count, n int) {
	tag := fmt.Sprintf("check%x", time.Now().UnixMilli())
	c := Config{Prefix: "USEPI/SIM/" + tag, Mode: "normal", Live: true, Period: period}
	var list []Signal
	for _, m := range models {
		if m.Linked {
			for _, s := range m.Signals {
				if s.Kind == "number" && s.IRI == "" && s.Key != "approved" {
					list = append(list, s)
				}
			}
		}
	}
	if n <= 0 {
		c.Bundle = n < 0
		list = allSignals(t)
		n = len(list)
	} else {
		list = list[:n]
	}
	sub := mqtt.NewClient(mqtt.NewClientOptions().AddBroker(broker).SetClientID(tag).SetAutoReconnect(false))
	tok := sub.Connect()
	if !tok.WaitTimeout(30 * time.Second) {
		t.Fatal("subscriber timeout")
	}
	if tok.Error() != nil {
		t.Fatal(tok.Error())
	}
	defer sub.Disconnect(100)
	type receipt struct {
		topic string
		b     []byte
		at    time.Time
	}
	ch := make(chan receipt, n*count+10)
	tok = sub.Subscribe(c.Prefix+"/#", 0, func(_ mqtt.Client, m mqtt.Message) { ch <- receipt{m.Topic(), m.Payload(), time.Now()} })
	if !tok.WaitTimeout(30 * time.Second) {
		t.Fatal("subscriber timeout")
	}
	if tok.Error() != nil {
		t.Fatal(tok.Error())
	}
	if tok.(*mqtt.SubscribeToken).Result()[c.Prefix+"/#"] > 2 {
		t.Fatal("subscription rejected")
	}
	r := newRun(c)
	r.count = n
	defer r.cancel()
	go r.execute(list, broker, count)
	slots := map[string]map[string]bool{}
	deadline := time.After(60 * time.Second)
	var first, last time.Time
	for received := 0; received < n*count; received++ {
		select {
		case x := <-ch:
			if first.IsZero() {
				first = x.at
			}
			last = x.at
			var a []map[string]any
			if json.Unmarshal(x.b, &a) != nil || len(a) == 0 {
				t.Fatal("packet")
			}
			ts, _ := a[0]["sourceTimestamp"].(string)
			if ts == "" {
				ts = a[1]["value"].(string)
			}
			if slots[ts] == nil {
				slots[ts] = map[string]bool{}
			}
			if slots[ts][x.topic] {
				t.Fatal("duplicate")
			}
			slots[ts][x.topic] = true
		case <-deadline:
			t.Fatal("timeout", received, r.status(), len(slots))
		}
	}
	<-r.done
	if len(slots) != count || r.sent.Load() != int64(n*count) || r.problem != "" {
		t.Fatal(len(slots))
	}
	for _, slot := range slots {
		for _, s := range list {
			if !slot[c.Prefix+"/"+s.Path] {
				t.Fatal("missing", s.Path)
			}
		}
	}
	t.Log(stamp(time.Now()), broker, c.Prefix, "received", n*count, "window", last.Sub(first), r.status())
}
func allSignals(t *testing.T) []Signal {
	c := Config{Prefix: "USEPI/SIM/all", Period: 10, Mode: "normal"}
	for _, m := range models {
		c.IDs = append(c.IDs, m.ID)
	}
	list, err := selectSignals(c)
	if err != nil || len(list) != 2117 {
		t.Fatal(err, len(list))
	}
	return list
}
func TestFullCatalogRate(t *testing.T) {
	all := allSignals(t)
	r := newRun(Config{Period: 10, Mode: "load", Prefix: "USEPI/SIM/offline"})
	r.count = len(all)
	start := time.Now()
	r.execute(all, "", 200)
	t.Log(time.Since(start), r.status())
	if r.sent.Load() != int64(len(all)*200) {
		t.Fatal("partial frames")
	}
}
func TestIsolated(t *testing.T) {
	p := os.Getenv("SG_LAB")
	if p == "" {
		t.Skip()
	}
	for _, n := range []int{8, 64, 128, 256, -1, 0} {
		verify(t, "tcp://127.0.0.1:"+p, 10, 20, n)
		if n == 0 {
			verify(t, "tcp://127.0.0.1:"+p, 100, 20, 0)
		}
	}
}
func TestHeatRead(t *testing.T) {
	if os.Getenv("SG_VERIFY") != "yes" {
		t.Skip()
	}
	sub := mqtt.NewClient(mqtt.NewClientOptions().AddBroker("tcp://demo.blue-traktor.com:1883").SetClientID(fmt.Sprintf("read%x", time.Now().UnixMilli())).SetAutoReconnect(false))
	tok := sub.Connect()
	if !tok.WaitTimeout(30 * time.Second) {
		t.Fatal("subscriber timeout")
	}
	if tok.Error() != nil {
		t.Fatal(tok.Error())
	}
	defer sub.Disconnect(100)
	ch := make(chan string, 1)
	tok = sub.Subscribe("USEPI/HTS-001/#", 0, func(_ mqtt.Client, m mqtt.Message) {
		select {
		case ch <- m.Topic():
		default:
		}
	})
	if !tok.WaitTimeout(30 * time.Second) {
		t.Fatal("subscriber timeout")
	}
	if tok.Error() != nil {
		t.Fatal(tok.Error())
	}
	select {
	case x := <-ch:
		t.Log("active", x)
	case <-time.After(20 * time.Second):
		t.Log("No publications during observation")
	}
}

func TestDynamics(t *testing.T) {
	var count int
	for _, s := range allSignals(t) {
		if s.Kind != "number" || s.Key == "approved" || strings.HasPrefix(s.Key, "YIELD-") {
			continue
		}
		var values [3]float64
		for j, sec := range []float64{0, 13, 82} {
			var data []map[string]any
			if err := json.Unmarshal(s.packet(stamp(time.Now()), sec, "load"), &data); err != nil {
				t.Fatal(err)
			}
			values[j] = data[0]["value"].(float64)
		}
		if values[0] != values[1] || values[1] != values[2] {
			count++
		}
	}
	t.Log("changing numeric signals", count)
	if count < 1900 {
		t.Fatal("dynamics")
	}
}
func TestStandGuard(t *testing.T) {
	if _, e := selectSignals(Config{Prefix: "USEPI", Live: true, Period: 10, Mode: "normal", IDs: []string{models[0].ID}}); e == nil {
		t.Fatal("unsafe route")
	}
}
