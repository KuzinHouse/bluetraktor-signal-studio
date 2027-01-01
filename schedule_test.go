package main

import (
	"bytes"
	"testing"
)

func TestCycleBoundaries(t *testing.T) {
	c := Config{Mode: "normal", Period: 10, Cycle: []Stage{{"eco", 1}, {"pulse", 2}}}
	if !c.validSchedule() {
		t.Fatal(c)
	}
	for _, x := range [][3]int64{{0, 0, 1000}, {999, 0, 1}, {1000, 1, 2000}, {2999, 1, 1}, {3000, 0, 1000}, {7000, 1, 2000}} {
		i, left := phaseAt(c.Cycle, x[0])
		if int64(i) != x[1] || left != x[2] {
			t.Fatal(x, i, left)
		}
	}
	for _, v := range []Stage{{"eco", 0}, {"eco", 86401}, {"other", 2}} {
		c.Cycle[0] = v
		if c.validSchedule() {
			t.Fatal(v)
		}
	}
}
func TestModePackets(t *testing.T) {
	c := Config{Mode: "normal", Period: 10}
	for _, m := range []string{"normal", "eco", "pulse", "surge", "thermal", "vibration", "unstable", "drift", "load"} {
		c.Cycle = append(c.Cycle, Stage{m, 1})
	}
	for _, model := range models {
		for _, s := range model.Signals {
			enc := s.scheduled(c, true)
			for i, v := range c.Cycle {
				ts := "2026-01-01T00:00:00.000Z"
				x := float64(i) + .51
				if !bytes.Equal(enc(ts, x), s.packet(ts, x, v.Mode)) {
					t.Fatal(s.Path, v)
				}
			}
		}
	}
}
