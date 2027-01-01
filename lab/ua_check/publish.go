package main

import (
	"context"
	"fmt"
	"github.com/gopcua/opcua"
	"github.com/gopcua/opcua/ua"
	"time"
)

type delivery struct {
	lane int
	seq  uint32
	data *ua.NotificationMessage
	err  error
}

func request[T any](ctx context.Context, c *opcua.Client, req ua.Request) (T, error) {
	var out T
	err := c.Send(ctx, req, func(v ua.Response) error {
		if status := v.Header().ServiceResult; status != ua.StatusOK {
			return status
		}
		var ok bool
		out, ok = any(v).(T)
		if !ok {
			return fmt.Errorf("unexpected response %T", v)
		}
		return nil
	})
	return out, err
}

// Replenish three independent Publish requests. Sequence numbers, not
// goroutine scheduling, determine when a response can be consumed.
func publish(ctx context.Context, c *opcua.Client, lane int, id uint32, out chan<- delivery) {
	var acks []*ua.SubscriptionAcknowledgement
	for ctx.Err() == nil {
		res, err := request[*ua.PublishResponse](ctx, c, &ua.PublishRequest{SubscriptionAcknowledgements: acks})
		d := delivery{lane: lane}
		if err == nil {
			if res.SubscriptionID != id || res.NotificationMessage == nil {
				err = fmt.Errorf("unexpected subscription %d", res.SubscriptionID)
			}
			for _, status := range res.Results {
				if status != ua.StatusOK {
					err = status
				}
			}
		}
		if err == nil {
			d.data = res.NotificationMessage
			acks = nil
			if len(d.data.NotificationData) == 0 {
				continue
			}
			d.seq = d.data.SequenceNumber
			acks = []*ua.SubscriptionAcknowledgement{{SubscriptionID: id, SequenceNumber: d.seq}}
		}
		d.err = err
		select {
		case out <- d:
		case <-ctx.Done():
			return
		}
		if err != nil {
			return
		}
	}
}

type stream struct {
	warned                      bool
	start, end, ready, received int
	next                        uint32
	last                        time.Time
	pending                     map[uint32]delivery
}

func (s *stream) accept(d delivery) {
	if d.err != nil {
		panic(fmt.Errorf("lane %d next %d: %w", d.lane, s.next, d.err))
	}
	if d.seq < s.next || s.pending[d.seq].seq != 0 {
		panic("duplicate Publish")
	}
	s.pending[d.seq] = d
	if len(s.pending) > 64 {
		panic(fmt.Sprintf("lane %d sequence gap at %d", d.lane, s.next))
	}
}
