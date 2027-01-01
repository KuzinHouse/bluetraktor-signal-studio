package main

import (
	"testing"
	"time"
)

func TestPreparedOPCMatchesCatalog(t *testing.T) {
	cfg := Config{Prefix: "USEPI/SIM/opc", Mode: "normal", Period: 10}
	for _, mode := range []string{"normal", "load", "drift", "eco", "pulse", "surge", "thermal", "unstable", "vibration"} {
		cfg.Cycle = append(cfg.Cycle, Stage{Mode: mode, Seconds: 1})
	}
	for _, m := range models {
		cfg.IDs = append(cfg.IDs, m.ID)
	}
	list, err := selectSignals(cfg)
	if err != nil || len(list) != 2117 {
		t.Fatalf("catalog size %d error %v", len(list), err)
	}
	phases := make([]float64, len(list))
	for i := range list {
		phases[i] = list[i].phase()
	}
	stop := make(chan struct{})
	defer close(stop)
	epoch := time.Unix(1800000000, 0).UTC()
	batches := prepareOPC(stop, cfg, list, phases, epoch)
	for seq := 0; seq <= 900; seq++ {
		b := <-batches
		if b.mode != cfg.Cycle[seq/100%9].Mode || !b.target.Equal(epoch.Add(time.Duration(seq)*10*time.Millisecond)) {
			t.Fatalf("bad frame %d", seq)
		}
		if seq%100 > 1 && seq%100 != 99 {
			continue
		}
		ts := stamp(b.target)
		for i, s := range list {
			if want := opcSample(s, ts, float64(seq*10)/1000, b.mode, phases[i]); b.values[i] != want {
				t.Fatalf("sample mismatch frame=%d node=%s", seq, s.Path)
			}
		}
	}
}
