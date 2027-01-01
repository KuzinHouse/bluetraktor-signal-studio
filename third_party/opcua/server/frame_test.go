package server

import (
	"github.com/awcullen/opcua/ua"
	"testing"
	"time"
)

func TestFrameStream(t *testing.T) {
	srv := &Server{}
	a, b := &VariableNode{server: srv}, &VariableNode{server: srv}
	src := BindFrames([]*VariableNode{a, b}, 10*time.Millisecond)
	mi := &DataChangeMonitoredItem{node: b, stream: src, nextFrame: 1, queueSize: retainedFrames, discardOldest: true, timestampsToReturn: ua.TimestampsToReturnBoth, dataChangeFilter: ua.DataChangeFilter{Trigger: ua.DataChangeTriggerStatusValueTimestamp}}
	now := FrameNow().UTC()
	for i := 0; i < 3; i++ {
		src.Commit([]any{float64(i), true}, now.Add(time.Duration(i)*src.period))
	}
	if a.Value().Value != float64(2) || b.Value().Value != true || a.Value().SourceTimestamp != b.Value().SourceTimestamp {
		t.Fatal("inconsistent frame")
	}
	mi.collectFrames(FrameNow())
	mi.collectFrames(FrameNow())
	out, more := mi.drain(nil, 2)
	if len(out) != 2 || !more || out[1].Value.SourceTimestamp.Sub(out[0].Value.SourceTimestamp) != src.period {
		t.Fatal("timestamp trigger or partial drain")
	}
	out, more = mi.drain(nil, retainedFrames)
	if len(out) != 1 || more {
		t.Fatal("duplicate")
	}
	for i := 3; i < retainedFrames+4; i++ {
		src.Commit([]any{float64(i), true}, now.Add(time.Duration(i)*src.period))
	}
	mi.collectFrames(FrameNow())
	out, more = mi.drain(nil, retainedFrames)
	if len(out) != retainedFrames || more || uint32(out[0].Value.StatusCode)&ua.Overflow == 0 {
		t.Fatal("ring overflow must be visible")
	}
}

func TestQueueOverflowReported(t *testing.T) {
	for _, discard := range []bool{true, false} {
		mi := &DataChangeMonitoredItem{queueSize: 2, discardOldest: discard, sub: &Subscription{}}
		for range 3 {
			mi.enqueue(ua.DataValue{})
		}
		out, _ := mi.drain(nil, 2)
		idx := 1
		if discard {
			idx = 0
		}
		if uint32(out[idx].Value.StatusCode)&ua.Overflow == 0 {
			t.Fatal("overflow flag was lost")
		}
	}
}
