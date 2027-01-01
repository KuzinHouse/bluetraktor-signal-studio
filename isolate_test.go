package main

import (
	"encoding/binary"
	"io"
	"net"
	"os"
	"sync"
	"testing"
	"time"
)

// The loopback sink measures only TCP ingest. It is not a broker or a delivery receipt.
func TestLoopbackIngest(t *testing.T) {
	if os.Getenv("SG_INGEST") != "yes" {
		t.Skip()
	}
	all := allSignals(t)
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	var workers sync.WaitGroup
	results := make(chan int64, len(all))
	go func() {
		for range all {
			c, err := l.Accept()
			if err != nil {
				return
			}
			workers.Add(1)
			go func() {
				defer workers.Done()
				defer c.Close()
				c.SetDeadline(time.Now().Add(45 * time.Second))
				var head [2]byte
				if _, e := io.ReadFull(c, head[:]); e != nil || head[0] != 16 || head[1] > 127 {
					return
				}
				if _, e := io.CopyN(io.Discard, c, int64(head[1])); e != nil {
					return
				}
				if _, e := c.Write(binary.BigEndian.AppendUint32(nil, 0x20020000)); e != nil {
					return
				}
				n, _ := io.Copy(io.Discard, c)
				results <- n
			}()
		}
	}()
	cfg := Config{Prefix: "USEPI/SIM/local", Period: 10, Mode: "normal", Live: true}
	r := newRun(cfg)
	r.count = len(all)
	r.execute(all, "tcp://"+l.Addr().String(), 100)
	if r.problem != "" {
		t.Fatal(r.problem)
	}
	workers.Wait()
	var total int64
	for range all {
		select {
		case n := <-results:
			total += n
		default:
			t.Fatal("missing stream")
		}
	}
	t.Logf("ingress only bytes=%d sent=%d missed=%d spreadUs=%d", total, r.sent.Load(), r.missed.Load(), r.spread.Load())
	if r.sent.Load() != int64(100*len(all)) || r.missed.Load() > 0 {
		t.Error("publisher cadence failed")
	}
}
