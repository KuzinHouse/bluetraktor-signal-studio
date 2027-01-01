package main

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type sample struct {
	index   int
	at      time.Time
	payload []byte
}
type receiver struct {
	slab    []byte
	conn    net.Conn
	input   *bufio.Reader
	records []sample
	count   atomic.Int64
	err     error
}

// Parse the wire packet, recording time only once every byte is available.
func (s *receiver) readPacket() (byte, []byte, error) {
	kind, e := s.input.ReadByte()
	if e != nil {
		return 0, nil, e
	}
	for n, shift := 0, 0; shift < 28; shift += 7 {
		v, e := s.input.ReadByte()
		if e != nil {
			return 0, nil, e
		}
		n |= int(v&127) << shift
		if v < 128 {
			if n > 1048576 {
				return 0, nil, fmt.Errorf("frame too large")
			}
			var b []byte
			if n <= len(s.slab) {
				b = s.slab[:n:n]
				s.slab = s.slab[n:]
			} else {
				b = make([]byte, n)
			}
			_, e = io.ReadFull(s.input, b)
			return kind, b, e
		}
	}
	return 0, nil, fmt.Errorf("invalid length")
}
func (s *receiver) collect(allowed map[string]int) {
	for i := range s.records {
		kind, raw, e := s.readPacket()
		at := time.Now()
		if e != nil {
			s.err = e
			return
		}
		if kind != 48 || len(raw) < 3 {
			s.err = fmt.Errorf("PUBLISH header")
			return
		}
		n := int(binary.BigEndian.Uint16(raw)) + 2
		if n >= len(raw) {
			s.err = fmt.Errorf("invalid topic")
			return
		}
		id, ok := allowed[string(raw[2:n])]
		if !ok {
			s.err = fmt.Errorf("unexpected path")
			return
		}
		s.records[i] = sample{id, at, raw[n:]}
		s.count.Store(int64(i + 1))
	}
}
func listenLocal(t *testing.T, port string, names map[string]int, readers, ticks int) func() []sample {
	peers := make([]*receiver, readers)
	var wg sync.WaitGroup
	for k := range readers {
		c, e := net.DialTimeout("tcp4", "127.0.0.1:"+port, 3*time.Second)
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { c.Close() })
		s := &receiver{conn: c, input: bufio.NewReaderSize(c, 128*1024)}
		c.SetDeadline(time.Now().Add(60 * time.Second))
		peers[k] = s
		body := field(append(field(nil, "MQTT"), 4, 2, 0, 0), fmt.Sprintf("read-%d", k))
		if _, e = c.Write(append(fixed(nil, 16, len(body)), body...)); e != nil {
			t.Fatal(e)
		}
		h, a, e := s.readPacket()
		if e != nil || h != 32 || string(a) != "\x00\x00" {
			t.Fatal("connect", e)
		}
		body = []byte{0, 1}
		topics := map[string]int{}
		for path, i := range names {
			if i%readers == k {
				body = append(field(body, path), 0)
				topics[path] = i
			}
		}
		if _, e = c.Write(append(fixed(nil, 130, len(body)), body...)); e != nil {
			t.Fatal(e)
		}
		h, a, e = s.readPacket()
		if e != nil || h != 144 || len(a) != 2+len(topics) || binary.BigEndian.Uint16(a) != 1 {
			t.Fatal("subscribe", e)
		}
		for _, rc := range a[2:] {
			if rc != 0 {
				t.Fatal("subscription rejected")
			}
		}
		s.records = make([]sample, len(topics)*ticks)
		s.slab = make([]byte, len(s.records)*400)
		for i := 0; i < len(s.slab); i += 4096 {
			s.slab[i] = 1
		}
		wg.Add(1)
		go func() { defer wg.Done(); s.collect(topics) }()
	}
	return func() []sample {
		for _, s := range peers {
			s.conn.SetReadDeadline(time.Now().Add(15 * time.Second))
		}
		wg.Wait()
		all := make([]sample, 0, len(names)*ticks)
		for _, s := range peers {
			if s.err != nil {
				t.Errorf("receive: %v", s.err)
			}
			all = append(all, s.records[:s.count.Load()]...)
		}
		return all
	}
}
