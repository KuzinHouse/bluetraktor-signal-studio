package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestFleet04285(t *testing.T) {
	for i, want := range []string{"normal", "high", "reduced", "recovery", "normal"} {
		at := fleetStart.Add(time.Duration(i) * 20 * time.Second)
		mode, f := fleetFrame(at)
		if mode != want || len(f) != 7 {
			t.Fatal(mode, len(f))
		}
		for topic, b := range f {
			var a []Node
			if !strings.HasPrefix(topic, fleetRoot) || json.Unmarshal(b, &a) != nil || len(a) < 3 || !strings.HasSuffix(topic, "/"+a[0].ID) || a[1].ID != "timestamp" || a[1].Value != at.Format("2006-01-02T15:04:05.000Z") || a[len(a)-1].Value != float64(100) {
				t.Fatal(topic, string(b))
			}
		}
	}
}
