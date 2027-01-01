package main

import (
	"os"
	"testing"
)

func TestLocalCycleClock(t *testing.T) {
	if os.Getenv("SG_CYCLE_TEST") != "1" {
		t.Skip("full clock test")
	}
	list := allSignals(t)
	c := Config{Prefix: "USEPI/SIM/local-preview", Period: 10, Mode: "normal"}
	for _, name := range []string{"normal", "load", "drift", "eco", "pulse", "surge", "thermal", "unstable", "vibration"} {
		c.Cycle = append(c.Cycle, Stage{name, 1})
	}
	r := newRun(c)
	r.count = len(list)
	r.execute(list, "", 1000)
	t.Logf("ticks=%d calculated=%d lastMs=%d missed=%d overruns=%d completionUs=%d err=%s", r.ticks.Load(), r.sent.Load(), r.elapsed.Load(), r.missed.Load(), r.overruns.Load(), r.completion.Load(), r.problem)
	if r.ticks.Load() != 1000 || r.sent.Load() != 2117000 || r.elapsed.Load() != 9990 || r.missed.Load() != 0 || r.problem != "" {
		t.Error("incomplete source sequence")
	}
	if r.overruns.Load() != 0 {
		t.Error("deadline exceeded")
	}
}
