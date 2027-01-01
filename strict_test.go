package main

import (
	"encoding/json"
	"fmt"
	mqtt "github.com/eclipse/paho.mqtt.golang"
	"os"
	"testing"
	"time"
)

// Local acceptance check. TestIsolated measures throughput, this test also gates on cadence.
func TestStrictCatalog(t *testing.T) {
	port := os.Getenv("SG_LAB")
	if port == "" {
		t.Skip("requires lab broker")
	}
	broker := labPublisher(port)
	const ticks = 100
	signals := allSignals(t)
	prefix := fmt.Sprintf("USEPI/SIM/lab%x", time.Now().UnixNano())
	cfg := Config{Prefix: prefix, Period: 10, Live: true, Mode: "normal"}
	r := newRun(cfg)
	defer r.cancel()
	r.count = len(signals)
	names := map[string]int{}
	for i, s := range signals {
		names[prefix+"/"+s.Path] = i
	}
	n := len(names)
	var collect func() []sample
	if os.Getenv("SG_RECEIVER") == "wire" {
		collect = listenLocal(t, port, names, 16, ticks)
	} else {
		samples := make(chan sample, n*ticks+1)
		check := func(tok mqtt.Token) {
			if !tok.WaitTimeout(8*time.Second) || tok.Error() != nil {
				t.Fatal("MQTT", tok.Error())
			}
		}
		const readers = 16
		for k := 0; k < readers; k++ {
			sub := mqtt.NewClient(mqtt.NewClientOptions().AddBroker(broker).SetClientID(fmt.Sprintf("lab-receiver-%d", k)).SetAutoReconnect(false))
			check(sub.Connect())
			defer sub.Disconnect(100)
			topics := map[string]byte{}
			for name, i := range names {
				if i%readers == k {
					topics[name] = 0
				}
			}
			tok := sub.SubscribeMultiple(topics, func(_ mqtt.Client, msg mqtt.Message) {
				if idx, ok := names[msg.Topic()]; ok {
					select {
					case samples <- sample{idx, time.Now(), msg.Payload()}:
					default:
					}
				}
			})
			check(tok)
			if len(tok.(*mqtt.SubscribeToken).Result()) != len(topics) {
				t.Fatal("incomplete subscription")
			}
			for _, v := range tok.(*mqtt.SubscribeToken).Result() {
				if v != 0 {
					t.Fatal("rejected subscription")
				}
			}
		}
		collect = func() []sample {
			end := time.Now().Add(15 * time.Second)
			for len(samples) < ticks*n && time.Now().Before(end) {
				time.Sleep(20 * time.Millisecond)
			}

			out := make([]sample, len(samples))
			for i := range out {
				out[i] = <-samples
			}
			return out
		}
	}
	go r.execute(signals, broker, ticks)
	select {
	case <-r.done:
	case <-time.After(45 * time.Second):
		t.Fatal("publisher timeout")
	}
	t.Logf("models=%d topics=%d ticks=%d sent=%d missed=%d maxSpreadMs=%.3f lateMs=%.3f err=%q", len(models), n, r.ticks.Load(), r.sent.Load(), r.missed.Load(), float64(r.spread.Load())/1000, float64(r.late.Load())/1000, r.problem)
	records := collect()
	seen := make([]int, n)
	prev := make([]time.Time, n)
	slots := map[time.Time]int{}
	var first, last time.Time
	recvPrev := make([]time.Time, n)
	var maxGap time.Duration
	var largestWindow time.Duration
	bounds := map[time.Time][2]time.Time{}
	var skipped, bytesTotal int
	total := len(records)
	for _, x := range records {
		if first.IsZero() || x.at.Before(first) {
			first = x.at
		}
		if last.Before(x.at) {
			last = x.at
		}
		bytesTotal += len(x.payload)
		var packet []struct {
			Timestamp string          `json:"sourceTimestamp"`
			Value     json.RawMessage `json:"value"`
		}
		if json.Unmarshal(x.payload, &packet) != nil || len(packet) == 0 {
			t.Fatal("bad packet")
		}
		ts := packet[0].Timestamp
		if ts == "" && len(packet) > 1 {
			if json.Unmarshal(packet[1].Value, &ts) != nil {
				t.Fatal("bad timestamp")
			}
		}
		now, err := time.Parse(time.RFC3339Nano, ts)
		if err != nil {
			t.Fatal(err)
		}
		if !prev[x.index].IsZero() {
			dt := now.Sub(prev[x.index])
			if dt <= 0 || dt%(10*time.Millisecond) != 0 {
				t.Fatal("invalid sequence", dt)
			}
			skipped += int(dt/(10*time.Millisecond)) - 1
		}
		if !recvPrev[x.index].IsZero() {
			maxGap = max(maxGap, x.at.Sub(recvPrev[x.index]))
		}
		recvPrev[x.index] = x.at
		b := bounds[now]
		if b[0].IsZero() || x.at.Before(b[0]) {
			b[0] = x.at
		}
		if x.at.After(b[1]) {
			b[1] = x.at
		}
		bounds[now] = b
		largestWindow = max(largestWindow, b[1].Sub(b[0]))
		prev[x.index] = now
		seen[x.index]++
		slots[now]++
	}
	complete := 0
	for _, num := range seen {
		if num == ticks {
			complete++
		}
	}
	t.Logf("topicsWith100Samples=%d uniqueTimestamps=%d received=%d expected=%d skippedTopicIntervals=%d receiptWindow=%v payloadMB=%.2f", complete, len(slots), total, n*ticks, skipped, last.Sub(first), float64(bytesTotal)/1e6)
	t.Logf("maxArrivalGap=%s maxArrivalSpanPerTick=%s", maxGap, largestWindow)
	if r.ticks.Load() != ticks || r.sent.Load() != int64(n*ticks) || r.connected.Load() != int64(n) || r.spread.Load() >= 10000 || r.late.Load() >= 10000 || complete != n || len(slots) != ticks || skipped != 0 || r.missed.Load() != 0 || r.problem != "" || last.Sub(first) > ticks*10*time.Millisecond {
		t.Error("strict cadence or completeness failed")
	}
}
