package server

import (
	"github.com/awcullen/opcua/ua"
	"sync"
	"sync/atomic"
	"time"
)

const retainedFrames = 1024

// FrameSource retains immutable samples at the source rate. Single producer.
type FrameSource struct {
	wake   sync.Map
	period time.Duration
	latest atomic.Pointer[frame]
	ring   [retainedFrames]atomic.Pointer[frame]
}
type frame struct {
	seq            uint64
	source, server time.Time
	values         []any
}

func (f *frame) value(i int) ua.DataValue {
	return ua.NewDataValue(f.values[i], ua.Good, f.source, 0, f.server, 0)
}

// BindFrames must run before Serve. Only bind public read-only scalar nodes.
func BindFrames(nodes []*VariableNode, period time.Duration) *FrameSource {
	fs := &FrameSource{period: period}
	for i, n := range nodes {
		n.server.source = fs
		n.frames = fs
		n.column = i
	}
	return fs
}

// Commit takes ownership of values. The caller must never mutate them again.
func (fs *FrameSource) Commit(values []any, source time.Time) {
	seq := uint64(1)
	if prev := fs.latest.Load(); prev != nil {
		seq = prev.seq + 1
	}
	f := &frame{seq, source, FrameNow().UTC(), values}
	fs.ring[seq%retainedFrames].Store(f)
	fs.latest.Store(f)
	fs.wake.Range(func(k, v any) bool {
		select {
		case k.(chan struct{}) <- struct{}{}:
		default:
		}
		return true
	})
}
func (mi *DataChangeMonitoredItem) collectFrames(tn time.Time) {
	fs := mi.stream
	head := fs.latest.Load()
	if head == nil {
		return
	}
	for mi.nextFrame <= head.seq {
		lost := head.seq-mi.nextFrame >= retainedFrames
		if lost {
			mi.nextFrame = head.seq - (retainedFrames - 1)
		}
		f := fs.ring[mi.nextFrame%retainedFrames].Load()
		if f == nil || f.seq != mi.nextFrame || f.server.After(tn) {
			return
		}
		mi.nextFrame++
		v := f.value(mi.node.(*VariableNode).column)
		if lost {
			v.StatusCode |= ua.StatusCode(ua.InfoTypeDataValue | ua.Overflow)
		}
		if lost || mi.isDataChange(v, mi.previousQueuedValue) {
			mi.enqueue(withTimestamps(v, mi.timestampsToReturn))
			mi.previousQueuedValue = v
		}
	}
}
