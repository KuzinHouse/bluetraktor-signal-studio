package main

import (
	"encoding/json"
	"fmt"
	mqtt "github.com/eclipse/paho.mqtt.golang"
	"math"
	"os"
	"testing"
	"time"
)

func TestHeatPair(t *testing.T) {
	if os.Getenv("SG_HEAT") != "yes" {
		t.Skip("requires authorised synthetic stand")
	}
	const broker = "tcp://demo.blue-traktor.com:1883"
	c := Config{Live: true, Period: 10, Prefix: "USEPI", Mode: "normal"}
	for _, m := range models {
		if m.Title == "HTS-001 · TE-101 · Определения каналов и наблюдений" || m.Title == "HTS-001 · TE-102 · Определения каналов и наблюдений" {
			c.IDs = append(c.IDs, m.ID)
		}
	}
	list, err := selectSignals(c)
	if err != nil || len(list) != 2 {
		t.Fatal(err)
	}
	sub := mqtt.NewClient(mqtt.NewClientOptions().AddBroker(broker).SetClientID(fmt.Sprintf("h%x", time.Now().UnixNano())).SetAutoReconnect(false).SetConnectTimeout(12 * time.Second))
	check := func(tok mqtt.Token) {
		if !tok.WaitTimeout(16*time.Second) || tok.Error() != nil {
			t.Fatal("MQTT", tok.Error())
		}
	}
	check(sub.Connect())
	defer sub.Disconnect(150)
	ch := make(chan mqtt.Message, 100)
	targets := map[string]byte{}
	for _, s := range list {
		targets["USEPI/"+s.Path] = 0
	}
	check(sub.SubscribeMultiple(targets, func(_ mqtt.Client, m mqtt.Message) {
		select {
		case ch <- m:
		default:
		}
	}))
	select {
	case <-ch:
		t.Fatal("Existing stream. Stopped before transmission")
	case <-time.After(8 * time.Second):
	}
	r := newRun(c)
	r.count = 2
	defer r.cancel()
	go r.execute(list, broker, 8)
	slots := map[string]map[string]float64{}
	var start, end time.Time
	deadline := time.After(30 * time.Second)
	for range 16 {
		select {
		case msg := <-ch:
			if start.IsZero() {
				start = time.Now()
			}
			end = time.Now()
			var values []map[string]any
			if json.Unmarshal(msg.Payload(), &values) != nil || len(values) != 2 || msg.Retained() {
				t.Fatal("payload")
			}
			v := values[0]
			if v["sourceId"] != "signal-studio" || v["isSimulation"] != true || v["sourceKind"] != "SYNTHETIC" || v["unit"] != "°C" || v["quality"] != "GOOD" {
				t.Fatal("metadata")
			}
			ts := v["sourceTimestamp"].(string)
			if values[1]["@id"] != "timestamp" || values[1]["@type"] != "value" || values[1]["value"] != ts {
				t.Fatal("timestamp does not match sourceTimestamp")
			}
			if slots[ts] == nil {
				slots[ts] = map[string]float64{}
			}
			slots[ts][msg.Topic()] = v["value"].(float64)
		case <-deadline:
			t.Fatal("timeout", r.status())
		}
	}
	<-r.done
	if len(slots) != 8 || r.missed.Load() != 0 {
		t.Fatal(r.status())
	}
	for _, slot := range slots {
		if len(slot) != 2 || slot["USEPI/HTS-001/TE-101/temperature"] <= slot["USEPI/HTS-001/TE-102/temperature"] {
			t.Fatal("inconsistent temperatures")
		}
	}
	t.Log(stamp(time.Now()), broker, targets, "16/16 received, 8 shared timestamps, window", end.Sub(start), r.status())
}
func TestHeatBalance(t *testing.T) {
	for _, sec := range []float64{0, 15, 125} {
		vals := map[string]float64{}
		for _, s := range allSignals(t) {
			if s.IRI != "" && s.Kind == "number" {
				var a []map[string]any
				json.Unmarshal(s.heat(stamp(time.Now()), sec, "load"), &a)
				vals[s.Path] = a[0]["value"].(float64)
			}
		}
		q := vals["HTS-001/FT-101/volumeFlow"]
		dt := vals["HTS-001/TE-101/temperature"] - vals["HTS-001/TE-102/temperature"]
		if q <= 0 || dt <= 0 || math.Abs(4.18*q*dt-vals["HTS-001/HTS-001/thermalPower"]) > .0001 {
			t.Fatal("thermal balance")
		}
	}
}
