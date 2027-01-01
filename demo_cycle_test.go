package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	mqtt "github.com/eclipse/paho.mqtt.golang"
	"os"
	"strings"
	"testing"
	"time"
)

func TestDemoCycleReadback(t *testing.T) {
	if os.Getenv("SG_CHECK_PUMP_CYCLE") != "1" {
		t.Skip("explicit bounded demo test")
	}
	const broker = "tcp://demo.blue-traktor.com:1883"
	cfg := Config{IDs: []string{"6ac7f7fa7968b8ef5d20506a"}, Period: 100, Mode: "normal", Prefix: "USEPI/SIM/studio-c4b53cc4", Live: true}
	for _, m := range []string{"normal", "load", "drift", "eco", "pulse", "surge", "thermal", "unstable", "vibration"} {
		cfg.Cycle = append(cfg.Cycle, Stage{m, 1})
	}
	list, err := selectSignals(cfg)
	if err != nil || len(list) != 7 {
		t.Fatal(err, len(list))
	}
	ticks := 105
	if os.Getenv("SG_PUMP_FAST") == "1" {
		cfg.Period = 10
		ticks = 1001
		for _, s := range list {
			if strings.HasSuffix(s.Path, "/dischargePressure") {
				list = []Signal{s}
				break
			}
		}
		if len(list) != 1 {
			t.Fatal("expected one pump pressure channel")
		}
	}
	expected := ticks * len(list)
	t.Logf("periodMs=%d expected=%d", cfg.Period, expected)
	targets := map[string]byte{}
	signals := map[string]Signal{}
	for _, s := range list {
		name := cfg.Prefix + "/" + s.Path
		targets[name] = 0
		signals[name] = s
	}
	check := func(tok mqtt.Token) {
		if !tok.WaitTimeout(8*time.Second) || tok.Error() != nil {
			t.Fatal("demo MQTT", tok.Error())
		}
	}
	sub := mqtt.NewClient(mqtt.NewClientOptions().AddBroker(broker).SetClientID(fmt.Sprintf("cyc%x", time.Now().UnixNano())).SetAutoReconnect(false))
	check(sub.Connect())
	defer sub.Disconnect(100)
	type sample struct {
		mqtt.Message
		received time.Time
	}
	records := make(chan sample, 1100)
	check(sub.SubscribeMultiple(targets, func(_ mqtt.Client, m mqtt.Message) {
		if !m.Retained() {
			select {
			case records <- sample{m, time.Now()}:
			default:
			}
		}
	}))
	select {
	case <-records:
		t.Fatal("topic is active")
	case <-time.After(2 * time.Second):
	}
	r := newRun(cfg)
	defer r.cancel()
	r.count = len(list)

	r.execute(list, broker, ticks)
	deadline := time.Now().Add(8 * time.Second)
	for len(records) < expected && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	t.Logf("ticks=%d missed=%d sent=%d received=%d error=%q", r.ticks.Load(), r.missed.Load(), r.sent.Load(), len(records), r.problem)
	if len(records) != expected || r.sent.Load() != int64(expected) {
		t.Fatal("incomplete readback")
	}
	prev := map[string]time.Time{}
	var epoch time.Time
	counts := map[string]int{}
	modes := map[string]int{}
	var maxGap, maxDelay time.Duration
	arrivals := map[string]time.Time{}
	outside := 0
	period := time.Duration(cfg.Period) * time.Millisecond
	for len(records) > 0 {
		m := <-records
		name := m.Topic()
		var v []Node
		if json.Unmarshal(m.Payload(), &v) != nil || len(v) < 2 {
			t.Fatal("invalid JSON")
		}
		ts := v[1].Value.(string)
		at, e := time.Parse(time.RFC3339Nano, ts)
		if e != nil {
			t.Fatal(e)
		}
		if epoch.IsZero() {
			epoch = at
		}
		if counts[name] == 0 && at != epoch || counts[name] > 0 && at.Sub(prev[name]) != time.Duration(cfg.Period)*time.Millisecond {
			t.Errorf("interval mismatch %s %v", name, at)
		}
		if prevArrival, ok := arrivals[name]; ok {
			maxGap = max(maxGap, m.received.Sub(prevArrival))
		}
		arrivals[name] = m.received
		delay := m.received.Sub(at)
		maxDelay = max(maxDelay, delay)
		if delay >= period {
			outside++
		}
		prev[name] = at
		counts[name]++
		if counts[name] == ticks {
			t.Logf("final=%s bytes=%d ts=%s", name, len(m.Payload()), ts)
		}
		dt := at.Sub(epoch)
		idx, _ := phaseAt(cfg.Cycle, dt.Milliseconds())
		mode := cfg.Cycle[idx].Mode
		modes[mode]++
		if !bytes.Equal(signals[name].packet(ts, dt.Seconds(), mode), m.Payload()) {
			t.Fatal("unexpected payload", name, ts, mode)
		}
	}
	t.Logf("MQTT subscriber outsidePeriod=%d maxDelayUs=%d maxArrivalGapUs=%d senderOverruns=%d senderMaxCompletionUs=%d", outside, maxDelay.Microseconds(), maxGap.Microseconds(), r.overruns.Load(), r.completion.Load())
	t.Logf("first=%s channels=%d packetsPerMode=%v", stamp(epoch), len(counts), modes)
	if len(counts) != len(list) || len(modes) != 9 || r.missed.Load() != 0 {
		t.Fail()
	}
	for _, n := range counts {
		if n != ticks {
			t.Fail()
		}
	}
}
