package main

import (
	"fmt"
	"io"
	"net"
	"runtime"
	"sync"
	"time"
)

// Two banks keep packet preparation off the current write's critical path.
// A channel close releases every dedicated socket writer for this frame.
// At most one frame is in flight. A late frame is counted, never replayed.
type wave struct {
	gate   chan struct{}
	leaves []chan struct{}
	done   sync.WaitGroup
	next   *wave
	bank   int
	stop   bool
}

func newWave(n, bank int) *wave {
	w := &wave{gate: make(chan struct{}), bank: bank}
	if n >= 512 {
		w.leaves = make([]chan struct{}, 16)
		for j := range w.leaves {
			w.leaves[j] = make(chan struct{})
		}
	}
	w.done.Add(n)
	return w
}

type streamBuffers struct {
	data          [2][]byte
	offset        [2]int
	start, finish time.Time
	_             [16]byte // keep adjacent writer records on separate cache lines
}

func (r *Run) parallelLanes(lanes []lane, rounds int) {

	n := len(lanes)
	total := 0
	buffers := make([]streamBuffers, n)
	var workers sync.WaitGroup
	w := newWave(n, 0)
	var pending sync.WaitGroup
	pending.Add(n)
	workers.Add(n + len(w.leaves))
	// One common event fans out to independent queues in parallel. Only
	// the leaf owner closes its channel, including on cancellation.
	for group := range w.leaves {
		go func(cur *wave) {
			defer workers.Done()
			for {
				<-cur.gate
				close(cur.leaves[group])
				if cur.stop {
					return
				}
				cur = cur.next
			}
		}(w)
	}
	for k := range lanes {
		l, b := &lanes[k], &buffers[k]
		total += len(l.enc)
		for j := range b.data {
			if len(l.enc) > 1 {
				b.data[j] = make([]byte, 0, 512*len(l.enc))
				continue
			}
			// The topic is immutable. Reserve the largest possible MQTT prefix
			// and fill the variable-length header immediately before that topic.
			b.data[j] = make([]byte, 5+len(l.names[0]), max(640, 5+len(l.names[0])))
			copy(b.data[j][5:], l.names[0])
		}
		go func(cur *wave) {
			defer workers.Done()
			write := dedicatedWriter(l.conn)
			refresh := time.Now().Add(time.Second + time.Duration(k%100)*10*time.Millisecond)
			l.conn.SetWriteDeadline(refresh.Add(4 * time.Second))
			pending.Done()
			for {
				if len(cur.leaves) > 0 {
					<-cur.leaves[k%len(cur.leaves)]
				} else {
					<-cur.gate
				}
				if cur.stop {
					return
				}
				if r.ctx.Err() == nil {
					b.start = time.Now()
					if !b.start.Before(refresh) {
						l.conn.SetWriteDeadline(b.start.Add(4 * time.Second))
						refresh = b.start.Add(2 * time.Second)
					}
					if err := write(b.data[cur.bank][b.offset[cur.bank]:]); err != nil {
						r.unsent.Add(int64(len(l.enc)))
						r.fail(err)
					} else {
						b.finish = time.Now()
						l.sent += int64(len(l.enc))
					}
				}
				next := cur.next
				cur.done.Done()
				cur = next
			}
		}(w)
	}
	pending.Wait()
	// Finish GC from TCP setup before the first scheduled frame.
	runtime.GC()
	defer func() { w.stop = true; close(w.gate); workers.Wait() }()
	step := time.Duration(r.cfg.Period) * time.Millisecond
	r.mu.Lock()
	r.state = "running"
	r.mu.Unlock()
	epoch := time.Now().Add(75 * time.Millisecond)
	epoch = epoch.Add(-time.Duration(epoch.Nanosecond() % 1000000))
	target := epoch
	// Reuse workers across frames. Resolve the mode once from the integer
	// clock for every topic, including exact cycle boundaries.
	type job struct {
		ts          string
		t           float64
		bank, stage int
	}
	const groups = 8
	var jobs [groups]chan job
	var ready sync.WaitGroup
	for g := range groups {
		jobs[g] = make(chan job, 1)
		go func() {
			for j := range jobs[g] {
				ts, t, bank := j.ts, j.t, j.bank
				for i := g * n / groups; i < (g+1)*n/groups; i++ {
					l := &lanes[i]
					b := &buffers[i]
					if len(l.enc) > 1 {
						packet := b.data[bank][:0]
						for k, enc := range l.stages[j.stage] {
							v := enc(ts, t)
							packet = fixed(packet, 48, len(l.names[k])+len(v))
							packet = append(packet, l.names[k]...)
							packet = append(packet, v...)
						}
						b.data[bank] = packet
						continue
					}
					payload := l.stages[j.stage][0](ts, t)
					b.data[bank], b.offset[bank] = fillPacket(b.data[bank], len(l.names[0]), payload)
				}
				ready.Done()
			}
		}()
	}
	defer func() {
		for _, ch := range jobs {
			close(ch)
		}
	}()
	prepare := func(at time.Time, bank int) {
		elapsed := at.Sub(epoch)
		j := job{stamp(at), elapsed.Seconds(), bank, r.cfg.stageIndex(elapsed.Milliseconds())}
		ready.Add(groups)
		for _, ch := range jobs {
			ch <- j
		}
		ready.Wait()
	}
	var releaseNs, writeNs, prepNs, waitNs, frames int64
	defer func() {
		if rounds > 0 && frames > 0 {
			fmt.Printf("timing frames=%d releaseMeanUs=%d lastWriteMeanUs=%d prepMeanUs=%d waitMeanUs=%d\n", frames, releaseNs/frames/1000, writeNs/frames/1000, prepNs/frames/1000, waitNs/frames/1000)
		}
	}()
	prepare(target, w.bank)
	for i := 0; rounds == 0 || i < rounds; i++ {
		next := newWave(n, 1-w.bank)
		w.next = next
		// Yield through most of the interval and reserve a short tail
		// for timer granularity in the local 100 Hz mode.
		tail := time.Duration(0)
		if step <= 20*time.Millisecond {
			tail = 700 * time.Microsecond
		}
		if wait := time.Until(target) - tail; wait > 0 {
			select {
			case <-time.After(wait):
			case <-r.ctx.Done():
				return
			}
		}
		if r.ctx.Err() != nil {
			return
		}
		for time.Until(target) > 0 {
			runtime.Gosched()
		}
		peak(&r.late, time.Since(target).Microseconds())
		r.elapsed.Store(target.Sub(epoch).Milliseconds())
		startRelease := time.Now()
		close(w.gate)
		released := time.Now()
		r.ticks.Add(1)
		upcoming := target.Add(step)
		if rounds != i+1 {
			prepare(upcoming, next.bank)
		}
		prepared := time.Now()
		w.done.Wait()
		completed := time.Now()
		w = next
		if r.ctx.Err() != nil {
			return
		}
		r.sent.Store(int64(i+1) * int64(total))
		lo, hi, end := buffers[0].start, buffers[0].start, buffers[0].finish
		for k := range buffers {
			x := buffers[k].start
			if buffers[k].finish.After(end) {
				end = buffers[k].finish
			}
			if x.Before(lo) {
				lo = x
			}
			if x.After(hi) {
				hi = x
			}
		}
		frames++
		releaseNs += released.Sub(startRelease).Nanoseconds()
		writeNs += end.Sub(startRelease).Nanoseconds()
		prepNs += prepared.Sub(released).Nanoseconds()
		waitNs += completed.Sub(prepared).Nanoseconds()
		peak(&r.spread, hi.Sub(lo).Microseconds())
		peak(&r.lastStart, hi.Sub(target).Microseconds())
		peak(&r.completion, end.Sub(target).Microseconds())
		if !end.Before(upcoming) {
			r.overruns.Add(1)
		}
		if rounds == i+1 {
			return
		}
		target = upcoming
		// Keep the source sequence intact during transient scheduling stalls.
		// Only unsent frames are eligible. Never repeat a completed write.
		// Fail explicitly instead of accumulating unbounded stale telemetry.
		if delay := time.Since(target); delay >= 25*step {
			r.fail(fmt.Errorf("Задержка отправки %v достигла 25 периодов. Сеанс остановлен", delay))
			return
		}
	}
}

func normalWrite(c net.Conn) func([]byte) error {
	return func(b []byte) error {
		n, err := c.Write(b)
		if err == nil && n != len(b) {
			return io.ErrShortWrite
		}
		return err
	}
}
func fillPacket(packet []byte, topicLen int, payload []byte) ([]byte, int) {
	var header [5]byte
	h := fixed(header[:0], 48, topicLen+len(payload))
	start := len(header) - len(h)
	copy(packet[start:5], h)
	return append(packet[:5+topicLen], payload...), start
}
