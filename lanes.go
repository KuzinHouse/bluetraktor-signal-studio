package main

import (
	"context"
	"encoding/binary"
	"fmt"
	mqtt "github.com/eclipse/paho.mqtt.golang"
	"io"
	"net"
	"net/url"
	"os"
	"sync"
	"time"
)

// MQTT 3.1.1 QoS 0. Each PUBLISH remains an independent MQTT packet.
func fixed(out []byte, kind byte, n int) []byte {
	out = append(out, kind)
	for {
		x := byte(n % 128)
		n /= 128
		if n != 0 {
			x |= 128
		}
		out = append(out, x)
		if n == 0 {
			return out
		}
	}
}
func field(b []byte, s string) []byte {
	return append(binary.BigEndian.AppendUint16(b, uint16(len(s))), s...)
}
func dialLane(ctx context.Context, u *url.URL, idx int) (net.Conn, error) {
	return dialConfigured(ctx, u, idx, nil)
}
func dialConfigured(ctx context.Context, u *url.URL, idx int, p *connectionSettings) (net.Conn, error) {
	addr := u.Host
	if u.Scheme == "unix" {
		if u.Host != "" || len(u.Path) < 2 || u.Path[0] != '/' {
			return nil, fmt.Errorf("Нужен абсолютный путь к локальному MQTT-сокету")
		}
		addr = u.Path
	}
	timeout := 6 * time.Second
	if p != nil {
		timeout = p.timeout()
	}
	c, e := (&net.Dialer{Timeout: timeout}).DialContext(ctx, u.Scheme, addr)
	if e != nil {
		return nil, e
	}
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	c.SetDeadline(time.Now().Add(timeout))
	body := append(field(nil, "MQTT"), 4, 2, 0, 0)
	user, password := os.Getenv("SG_MQTT_USER"), os.Getenv("SG_MQTT_PASSWORD")
	name := fmt.Sprintf("ss%x%04x", time.Now().UnixNano(), idx)
	if p != nil {
		user, password, name = p.Username, p.password, fmt.Sprintf("%s-%d", p.ClientID, idx)
	}
	if user != "" {
		body[7] |= 192
	}
	body = field(body, name)
	if user != "" {
		body = field(field(body, user), password)
	}
	_, e = c.Write(append(fixed(nil, 16, len(body)), body...))
	var ack [4]byte
	if e == nil {
		_, e = io.ReadFull(c, ack[:])
	}
	if e == nil && ack != [4]byte{32, 2, 0, 0} {
		e = fmt.Errorf("CONNACK %v", ack)
	}
	if e != nil {
		c.Close()
		return nil, e
	}
	c.SetDeadline(time.Time{})
	return c, nil
}

type lane struct {
	client            mqtt.Client
	payloads          [][]byte
	tokens            []mqtt.Token
	recoverConn       func() (net.Conn, error)
	conn              net.Conn
	stages            [][]func(string, float64) []byte
	enc               []func(string, float64) []byte
	names             [][]byte
	buf               []byte
	publish           chan *laneFrame
	sent              int64
	started, finished time.Time
}

// A producer owns the frame until all writes have completed. Workers
// always signal both barriers, including on cancellation or write failure.
type laneFrame struct {
	frame
	stage          int
	ready, written sync.WaitGroup
}

// Prepare a group on one CPU worker. The release barrier precedes all
// writes, each of which still has a dedicated goroutine and TCP stream.
func prepareGroup(lanes []lane, jobs <-chan *laneFrame, wg *sync.WaitGroup) {
	defer wg.Done()
	for f := range jobs {
		for j := range lanes {
			l := &lanes[j]
			buf := l.buf[:0]
			for i, encode := range l.stages[f.stage] {
				v := encode(f.stamp, f.elapsed)
				if l.client != nil {
					l.payloads[i] = v
					continue
				}
				buf = fixed(buf, 48, len(l.names[i])+len(v))
				buf = append(buf, l.names[i]...)
				buf = append(buf, v...)
			}
			l.buf = buf
		}
		for j := range lanes {
			lanes[j].publish <- f
		}
		f.ready.Done()
	}
}
func (l *lane) run(r *Run, wg *sync.WaitGroup) {
	defer wg.Done()
	var refresh time.Time
	for f := range l.publish {
		<-f.gate
		if r.ctx.Err() == nil {
			l.started = time.Now()
			if l.client != nil {
				if err := l.sendProfile(r.ctx, r.cfg.session); err != nil {
					r.unsent.Add(int64(len(l.enc)))
					r.fail(err)
					f.written.Done()
					continue
				}
			} else if l.conn != nil {
				if !l.started.Before(refresh) {
					l.conn.SetWriteDeadline(l.started.Add(4 * time.Second))
					refresh = l.started.Add(time.Second)
				}
				if _, err := l.conn.Write(l.buf); err != nil {
					// A failed QoS 0 write may have reached the peer. Never replay it.
					r.unsent.Add(int64(len(l.enc)))
					if l.recoverConn != nil && r.ctx.Err() == nil {
						l.conn.Close()
						r.sockets.Add(-1)
						r.connected.Add(-int64(len(l.enc)))
						c, e := l.recoverConn()
						if e == nil {
							l.conn = c
							refresh = time.Time{}
							r.connected.Add(int64(len(l.enc)))
							r.sockets.Add(1)
							r.reconnects.Add(1)
						} else {
							r.fail(e)
						}
					} else {
						r.fail(err)
					}
					f.written.Done()
					continue
				}
			}
			l.sent += int64(len(l.enc))
			l.finished = time.Now()
		}
		f.written.Done()
	}
}
func (r *Run) runLanes(signals []Signal, u *url.URL, rounds int) {
	var wg sync.WaitGroup
	count := len(signals)
	if r.cfg.Bundle && r.cfg.Live {
		count = min(count, 32, max(2, (count+63)/64))
	} else if !r.cfg.Live {
		count = min(8, count)
	}
	lanes := make([]lane, count)
	defer func() {
		r.cancel()
		wg.Wait()
		var final int64
		for i := range lanes {
			final += lanes[i].sent
		}
		r.sent.Store(final)
		for _, l := range lanes {
			if l.client != nil {
				l.client.Disconnect(100)
			}
			if l.conn != nil {
				l.conn.SetWriteDeadline(time.Now().Add(time.Second))
				l.conn.Write([]byte{224, 0})
				l.conn.Close()
			}
		}
		r.mu.Lock()
		r.sockets.Store(0)
		r.state = "stopped"
		r.mu.Unlock()
		close(r.done)
	}()
	for i, s := range signals {
		l := &lanes[i%count]
		enc := s.stageEncoders(r.cfg, true)
		if l.stages == nil {
			l.stages = make([][]func(string, float64) []byte, len(enc))
		}
		for stage, fn := range enc {
			l.stages[stage] = append(l.stages[stage], fn)
		}
		l.enc = l.stages[0]
		l.names = append(l.names, field(nil, r.cfg.Prefix+"/"+s.Path))
	}
	limit := make(chan bool, 12)
	for i := range lanes {
		select {
		case limit <- true:
		case <-r.ctx.Done():
			return
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-limit }()
			if r.cfg.Live {
				if p := r.cfg.session; p != nil && !p.fast() {
					client, err := p.open(r.ctx, i, r.fail)
					if err != nil {
						r.fail(err)
						return
					}
					l := &lanes[i]
					l.client = client
					l.payloads = make([][]byte, len(l.enc))
					l.tokens = make([]mqtt.Token, len(l.enc))
					r.sockets.Add(1)
					r.connected.Add(int64(len(l.enc)))
					return
				}
				var c net.Conn
				var e error
				for attempt := 0; attempt < 4; attempt++ {
					c, e = dialConfigured(r.ctx, u, i, r.cfg.session)
					if e == nil || r.ctx.Err() != nil || attempt == 3 {
						break
					}
					if _, ok := e.(net.Error); !ok && e != io.EOF && e != io.ErrUnexpectedEOF {
						break
					}
					select {
					case <-r.ctx.Done():
						return
					case <-time.After(time.Duration(1<<attempt) * time.Second):
					}
				}
				if e != nil {
					r.fail(fmt.Errorf("Не удалось подключить все каналы MQTT. Публикация не началась. %w", e))
					return
				}
				lanes[i].conn = c
				if r.cfg.session == nil && rounds == 0 && len(signals) <= 64 && u.String() == "tcp://demo.blue-traktor.com:1883" && prefix.MatchString(r.cfg.Prefix) {
					lanes[i].recoverConn = func() (net.Conn, error) {
						var last error
						for attempt := 0; attempt < 4; attempt++ {
							select {
							case <-r.ctx.Done():
								return nil, r.ctx.Err()
							case <-time.After(time.Second << attempt):
							}
							conn, err := dialConfigured(r.ctx, u, i, r.cfg.session)
							if err == nil {
								return conn, nil
							}
							last = err
							if _, ok := err.(net.Error); !ok && err != io.EOF && err != io.ErrUnexpectedEOF {
								break
							}
						}
						return nil, fmt.Errorf("Не удалось восстановить канал MQTT: %w", last)
					}
				}
			}
			if lanes[i].conn != nil {
				r.sockets.Add(1)
			}
			r.connected.Add(int64(len(lanes[i].enc)))
		}()
	}
	wg.Wait()
	if r.ctx.Err() != nil {
		return
	}
	if r.cfg.Live && (r.cfg.session == nil || r.cfg.session.fast()) && len(signals) >= 128 && (u.Hostname() == "127.0.0.1" || u.Scheme == "unix") {
		r.parallelLanes(lanes, rounds)
		return
	}
	for i := range lanes {
		l := &lanes[i]
		l.publish = make(chan *laneFrame, 1)
		l.buf = make([]byte, 0, 512*len(l.enc))
		wg.Add(1)
		go l.run(r, &wg)
	}
	groups := make([]chan *laneFrame, min(count, 32))
	for i := range groups {
		groups[i] = make(chan *laneFrame, 1)
		wg.Add(1)
		go prepareGroup(lanes[i*count/len(groups):(i+1)*count/len(groups)], groups[i], &wg)
	}
	defer func() {
		for _, ch := range groups {
			close(ch)
		}
		for i := range lanes {
			close(lanes[i].publish)
		}
	}()
	r.mu.Lock()
	r.state = "running"
	r.mu.Unlock()
	step := time.Duration(r.cfg.Period) * time.Millisecond
	epoch := time.Now().Add(10 * time.Millisecond)
	next := epoch
	for i := 0; rounds == 0 || i < rounds; i++ {
		if r.ctx.Err() != nil {
			return
		}
		f := &laneFrame{stage: r.cfg.stageIndex(next.Sub(epoch).Milliseconds()), frame: frame{stamp: stamp(next), elapsed: next.Sub(epoch).Seconds(), gate: make(chan struct{})}}
		f.ready.Add(len(groups))
		f.written.Add(count)
		for _, ch := range groups {
			ch <- f
		}
		f.ready.Wait()
		if delay := time.Until(next); delay > 0 {
			select {
			case <-time.After(delay):
			case <-r.ctx.Done():
				close(f.gate)
				f.written.Wait()
				return
			}
		}
		peak(&r.late, time.Since(next).Microseconds())
		r.elapsed.Store(next.Sub(epoch).Milliseconds())
		close(f.gate)
		r.ticks.Add(1)
		f.written.Wait()
		if r.ctx.Err() != nil {
			return
		}
		r.sent.Store(int64(i+1)*int64(len(signals)) - r.unsent.Load())
		lo, hi, end := lanes[0].started, lanes[0].started, lanes[0].finished
		for k := range lanes {
			t := lanes[k].started
			if lanes[k].finished.After(end) {
				end = lanes[k].finished
			}
			if t.Before(lo) {
				lo = t
			}
			if t.After(hi) {
				hi = t
			}
		}
		peak(&r.spread, hi.Sub(lo).Microseconds())
		{
			peak(&r.lastStart, hi.Sub(next).Microseconds())
			peak(&r.completion, end.Sub(next).Microseconds())
			if !end.Before(next.Add(step)) {
				r.overruns.Add(1)
			}
		}
		if rounds == i+1 {
			return
		}
		next = next.Add(step)
		// Keep every unsent sample in local computation. Record real
		// deadline misses independently. Never burst delayed traffic to MQTT.
		if !r.cfg.Live {
			if delay := time.Since(next); delay >= 25*step {
				r.fail(fmt.Errorf("Локальный расчёт отстаёт на %v. Сеанс остановлен", delay))
				return
			}
			continue
		}
		if over := time.Since(next); over >= 0 {
			skip := over/step + 1
			r.missed.Add(int64(skip))
			next = next.Add(skip * step)
		}
	}
}
