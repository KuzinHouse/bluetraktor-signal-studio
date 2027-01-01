package main

import (
	"net"
	"sync"
	"testing"
	"time"
)

func TestDisconnectNotReplayed(t *testing.T) {
	closed, peer := net.Pipe()
	closed.Close()
	peer.Close()
	good, other := net.Pipe()
	defer good.Close()
	defer other.Close()
	r := newRun(Config{})
	defer r.cancel()
	l := &lane{conn: closed, publish: make(chan *laneFrame, 1), enc: make([]func(string, float64) []byte, 1), buf: []byte{1}, recoverConn: func() (net.Conn, error) { return good, nil }}
	var wg sync.WaitGroup
	wg.Add(1)
	go l.run(r, &wg)
	defer func() { close(l.publish); wg.Wait() }()
	write := func() {
		f := &laneFrame{frame: frame{gate: make(chan struct{})}}
		f.written.Add(1)
		close(f.gate)
		l.publish <- f
		f.written.Wait()
	}
	write()
	if r.unsent.Load() != 1 || r.reconnects.Load() != 1 || l.sent != 0 || r.ctx.Err() != nil {
		t.Fatal(r.status())
	}
	l.buf[0] = 2
	var value [1]byte
	other.SetReadDeadline(time.Now().Add(time.Second))
	ch := make(chan error, 1)
	go func() { _, err := other.Read(value[:]); ch <- err }()
	write()
	if err := <-ch; err != nil || value[0] != 2 || l.sent != 1 {
		t.Fatal(err, value, l.sent)
	}
}
