package main

import "testing"

func BenchmarkFrame(b *testing.B) {
	src := allSignalsBench()
	enc := make([]func(string, float64) []byte, len(src))
	for i, s := range src {
		enc[i] = s.buildEncoder("normal", true)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, fn := range enc {
			if len(fn("2026-12-29T11:00:00.000Z", float64(i)/100)) == 0 {
				b.Fatal("empty")
			}
		}
	}
}
func allSignalsBench() []Signal {
	cfg := Config{Prefix: "USEPI/SIM/local", Mode: "normal", Period: 10}
	for _, m := range models {
		cfg.IDs = append(cfg.IDs, m.ID)
	}
	sig, err := selectSignals(cfg)
	if err != nil {
		panic(err)
	}
	return sig
}
