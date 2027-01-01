package main

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCycleReceipts(t *testing.T) {
	dir := os.Getenv("SG_AUDIT_DIR")
	if dir == "" {
		t.Skip()
	}
	files, _ := filepath.Glob(filepath.Join(dir, "reader-*.bin"))
	modes := strings.Fields("normal load drift eco pulse surge thermal unstable vibration")
	signals := map[string]Signal{}
	for _, s := range allSignals(t) {
		signals[s.Path] = s
	}
	counts := map[string]int{}
	var first time.Time
	total := 0
	frame := map[string]string{}
	for _, path := range files {
		f, e := os.Open(path)
		if e != nil {
			t.Fatal(e)
		}
		defer f.Close()
		r := bufio.NewReaderSize(f, 262144)
		var hdr [4]byte
		var data [65536]byte
		for {
			_, e = io.ReadFull(r, hdr[:])
			if e == io.EOF {
				break
			}
			if e != nil {
				t.Fatal(e)
			}
			b := data[:binary.BigEndian.Uint32(hdr[:])]
			if _, e = io.ReadFull(r, b); e != nil {
				t.Fatal(e)
			}
			n := 2 + int(binary.BigEndian.Uint16(b))
			p := strings.SplitN(string(b[2:n]), "/", 4)[3]
			s, ok := signals[p]
			if !ok {
				t.Fatal(p)
			}
			tick := counts[p]
			if first.IsZero() {
				var nodes []struct{ Value any }
				if e = json.Unmarshal(b[n:], &nodes); e != nil {
					t.Fatal(e)
				}
				first, e = time.Parse(time.RFC3339Nano, nodes[1].Value.(string))
				if e != nil {
					t.Fatal(e)
				}
			}
			ts := stamp(first.Add(time.Duration(tick) * 10 * time.Millisecond))
			want := s.packet(ts, float64(tick)/100, modes[tick/100%9])
			if !bytes.Equal(want, b[n:]) {
				t.Fatalf("tick=%d path=%s expected=%s got=%s", tick, p, want, b[n:])
			}
			if tick == 850 {
				frame[p] = string(b[n:])
			}
			counts[p]++
			total++
		}
	}
	for p := range signals {
		if counts[p] != 1000 {
			t.Fatal(p, counts[p])
		}
	}
	if len(frame) != 2117 {
		t.Fatal(len(frame))
	}
	t.Logf("matched=%d paths=%d ticks=1000 start=%s frame850=%s", total, len(frame), stamp(first), stamp(first.Add(8500*time.Millisecond)))
	out, e := os.OpenFile(filepath.Join(dir, "snapshot.json"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		t.Fatal(e)
	}
	if e = json.NewEncoder(out).Encode(frame); e != nil {
		t.Fatal(e)
	}
	if e = out.Close(); e != nil {
		t.Fatal(fmt.Sprint(e))
	}
}
