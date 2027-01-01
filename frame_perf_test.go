package main

import "testing"

func BenchmarkMQTTFrame(b *testing.B) {
	const ts = "2026-12-30T09:00:00.000Z"
	var enc []func(string, float64) []byte
	seen := map[string]bool{}
	for _, m := range models {
		for _, s := range m.Signals {
			if !seen[s.Path] {
				enc = append(enc, s.buildEncoder("load", true))
				seen[s.Path] = true
			}
		}
	}
	if len(enc) != 2117 {
		b.Fatal(len(enc))
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, f := range enc {
			if len(f(ts, float64(i)/100)) == 0 {
				b.Fatal("empty")
			}
		}
	}
}
