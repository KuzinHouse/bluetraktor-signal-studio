package main

import (
	"net"
	"testing"
	"time"
)

// No simulated writer can complete until every connection has entered
// Write. This detects accidental serialization, not hardware simultaneity.
type blockedPublish struct {
	net.Conn
	index   int
	arrived chan<- int
	release <-chan struct{}
}

func (*blockedPublish) SetWriteDeadline(time.Time) error { return nil }
func (p *blockedPublish) Write(b []byte) (int, error) {
	p.arrived <- p.index
	<-p.release
	return len(b), nil
}
func TestAllWritersInFlight(t *testing.T) {
	cfg := Config{Mode: "normal", Period: 10, Live: true}
	r := newRun(cfg)
	defer r.cancel()
	signals := allSignals(t)
	lanes := make([]lane, len(signals))
	arrived := make(chan int, len(lanes))
	release := make(chan struct{})
	for i, s := range signals {
		l := &lanes[i]
		l.conn = &blockedPublish{index: i, arrived: arrived, release: release}
		l.enc = []func(string, float64) []byte{s.buildEncoder("normal", true)}
		l.stages = [][]func(string, float64) []byte{l.enc}
		l.names = [][]byte{field(nil, "USEPI/SIM/unit/"+s.Path)}
	}
	done := make(chan struct{})
	go func() { r.parallelLanes(lanes, 1); close(done) }()
	timeout := time.NewTimer(10 * time.Second)
	defer timeout.Stop()
	ids := map[int]bool{}
	for len(ids) < len(lanes) {
		select {
		case i := <-arrived:
			ids[i] = true
		case <-timeout.C:
			close(release)
			t.Fatalf("only %d in flight", len(ids))
		}
	}
	close(release)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("shutdown blocked")
	}
	if r.sent.Load() != 2117 || len(ids) != 2117 {
		t.Fatal(len(ids), r.sent.Load())
	}
	t.Logf("simultaneous pending Write calls: %d", len(ids))
}
