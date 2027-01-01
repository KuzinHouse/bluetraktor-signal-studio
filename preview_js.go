package main

import (
	"encoding/json"
	"syscall/js"
	"time"
)

func synthesize(nominal, common, local, noise float64) float64 {
	return nominal * (((common*2+local)*.013 + noise) + 1)
}
func main() {
	byID := map[string][]Signal{}
	for _, m := range models {
		byID[m.ID] = m.Signals
	}
	js.Global().Set("studioPreview", js.FuncOf(func(_ js.Value, args []js.Value) any {
		if len(args) != 3 {
			return "[]"
		}
		list, mode, t := byID[args[0].String()], args[1].String(), args[2].Float()
		if len(list) == 0 || !validMode(mode) || !(t >= 0 && t < 1e9) {
			return "[]"
		}
		ts := stamp(time.Now())
		out := make([]json.RawMessage, 0, len(list))
		for _, s := range list {
			out = append(out, s.packet(ts, t, mode))
		}
		b, _ := json.Marshal(out)
		return string(b)
	}))
	select {}
}
