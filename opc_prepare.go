package main

import (
	"github.com/awcullen/opcua/server"
	"time"
)

type preparedOPC struct {
	target time.Time
	mode   string
	values []any
	built  time.Time
}

// Compute synthetic samples ahead of time without making them readable.
// Only the clock goroutine can commit a frame. No real input is extrapolated.
func prepareOPC(stop <-chan struct{}, cfg Config, list []Signal, phases []float64, epoch time.Time) <-chan preparedOPC {
	step := time.Duration(cfg.Period) * time.Millisecond
	depth := 0
	if cfg.Period <= 20 {
		depth = 8
	}
	out := make(chan preparedOPC, depth)
	go func() {
		defer close(out)
		for seq := int64(0); ; seq++ {
			target := epoch.Add(time.Duration(seq) * step)
			ms := seq * int64(cfg.Period)
			mode := cfg.Mode
			if len(cfg.Cycle) > 0 {
				mode = cfg.Cycle[cfg.stageIndex(ms)].Mode
			}
			values := make([]any, len(list))
			ts := stamp(target.UTC())
			t := float64(ms) / 1000
			common := commonMotion(t, mode)
			for i, s := range list {
				if s.IRI == "" && s.Kind != "boolean" && s.Kind != "string" {
					values[i] = s.numericWithCommon(t, mode, phases[i], common)
					continue
				}
				values[i] = opcSample(s, ts, float64(ms)/1000, mode, phases[i])
			}
			select {
			case <-stop:
				return
			case out <- preparedOPC{target, mode, values, server.FrameNow()}:
			}
		}
	}()
	return out
}
