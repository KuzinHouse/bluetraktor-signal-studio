package main

import (
	"github.com/gopcua/opcua/ua"
	"testing"
)

func TestPublishOrder(t *testing.T) {
	s := stream{next: 1, pending: map[uint32]delivery{}}
	for _, seq := range []uint32{2, 1, 3} {
		s.accept(delivery{seq: seq, data: &ua.NotificationMessage{SequenceNumber: seq}})
		for s.pending[s.next].data != nil {
			delete(s.pending, s.next)
			s.next++
		}
	}
	if s.next != 4 || len(s.pending) != 0 {
		t.Fatal(s)
	}
}
func TestDuplicateRejected(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("duplicate accepted")
		}
	}()
	s := stream{next: 1, pending: map[uint32]delivery{}}
	s.accept(delivery{seq: 2})
	s.accept(delivery{seq: 2})
}
