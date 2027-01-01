package main

import (
	"bytes"
	"testing"
	"time"
)

func TestRepeatedFrameEncoding(t *testing.T) {
	cfg := Config{Mode: "normal", Period: 10}
	for _, m := range []string{"normal", "load", "drift", "eco", "pulse", "surge", "thermal", "unstable", "vibration"} {
		cfg.Cycle = append(cfg.Cycle, Stage{m, 1})
	}
	start := time.Date(2026, 12, 31, 23, 59, 59, 990000000, time.UTC)
	for _, s := range allSignals(t) {
		f := s.scheduled(cfg, true)
		for _, ms := range []int64{0, 10, 990, 1000, 1010, 2000, 3000, 4000, 5000, 6000, 7000, 8000, 8990, 9000, 9010, 10000} {
			ts := stamp(start.Add(time.Duration(ms) * time.Millisecond))
			at := float64(ms) / 1000
			got := f(ts, at)
			want := s.packet(ts, at, cfg.Cycle[(ms/1000)%9].Mode)
			if !bytes.Equal(got, want) {
				t.Fatalf("wrong payload for %s at %d", s.Path, ms)
			}
		}
	}
}
