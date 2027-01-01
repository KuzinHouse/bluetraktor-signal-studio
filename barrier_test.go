package main

import (
	"testing"
	"time"
)

func TestStopAtBarrier(t *testing.T) {
	signals := allSignals(t)
	r := newRun(Config{Prefix: "USEPI/SIM/cancel", Mode: "normal", Period: 60000})
	go r.execute(signals, "", 0)
	deadline := time.Now().Add(4 * time.Second)
	for r.sent.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	r.cancel()
	select {
	case <-r.done:
		if r.sent.Load() != int64(len(signals)) || r.ticks.Load() != 1 {
			t.Fatal(r.status())
		}
	case <-time.After(2 * time.Second):
		t.Fatal("workers stranded at barrier")
	}
}
