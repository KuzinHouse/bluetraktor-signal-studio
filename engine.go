package main

import (
	"context"
	"fmt"
	mqtt "github.com/eclipse/paho.mqtt.golang"
	"net/url"
	"os"
	"sync"
	"sync/atomic"
	"time"
)

type Config struct {
	MQTT         *BrokerProfile `json:",omitempty"`
	session      *connectionSettings
	Cycle        []Stage
	IDs          []string
	Period       int
	Mode, Prefix string
	Live, Bundle bool
}
type Run struct {
	sessionID                                    string
	completion, lastStart, overruns              atomic.Int64
	elapsed                                      atomic.Int64
	reconnects, unsent                           atomic.Int64
	observed                                     map[string]time.Time
	cfg                                          Config
	ctx                                          context.Context
	cancel                                       context.CancelFunc
	mu                                           sync.Mutex
	state, problem                               string
	count                                        int
	sockets                                      atomic.Int64
	sent, missed, ticks, spread, late, connected atomic.Int64
	done                                         chan struct{}
}

func (r *Run) fail(err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ctx.Err() == nil {
		r.problem = err.Error()
		r.cancel()
	}
}
func (r *Run) status() any {
	r.mu.Lock()
	defer r.mu.Unlock()
	ms := r.elapsed.Load()
	step, remaining := phaseAt(r.cfg.Cycle, ms)
	mode := r.cfg.Mode
	if step >= 0 {
		mode = r.cfg.Cycle[step].Mode
	}
	return map[string]any{"sockets": r.sockets.Load(), "sessionID": r.sessionID, "lastStartUs": r.lastStart.Load(), "completionUs": r.completion.Load(), "overruns": r.overruns.Load(), "elapsedMs": ms, "activeMode": mode, "step": step, "remainingMs": remaining, "state": r.state, "error": r.problem, "sent": r.sent.Load(), "missed": r.missed.Load(), "ticks": r.ticks.Load(), "spread": float64(r.spread.Load()) / 1000, "late": float64(r.late.Load()) / 1000, "channels": r.count, "ready": r.connected.Load(), "recent": r.recent(), "reconnects": r.reconnects.Load(), "unsent": r.unsent.Load(), "config": r.cfg}
}
func newRun(c Config) *Run {
	ctx, cancel := context.WithCancel(context.Background())
	return &Run{sessionID: fmt.Sprint(time.Now().UnixNano()), cfg: c, ctx: ctx, cancel: cancel, state: "connecting", done: make(chan struct{})}
}

type frame struct {
	stamp   string
	elapsed float64
	gate    chan struct{}
	starts  chan time.Time
}

func (r *Run) worker(s Signal, broker string, id int, frames <-chan frame, ready chan<- bool, limit chan struct{}, wg *sync.WaitGroup) {
	defer wg.Done()
	var client mqtt.Client
	if r.cfg.Live {
		select {
		case limit <- struct{}{}:
		case <-r.ctx.Done():
			return
		}
		opts := mqtt.NewClientOptions().AddBroker(broker).SetClientID(fmt.Sprintf("sg%x-%x", time.Now().UnixNano(), id)).SetAutoReconnect(false).SetConnectTimeout(6 * time.Second).SetWriteTimeout(3 * time.Second).SetConnectionLostHandler(func(_ mqtt.Client, e error) { r.fail(e) })
		if u := os.Getenv("SG_MQTT_USER"); u != "" {
			opts.SetUsername(u).SetPassword(os.Getenv("SG_MQTT_PASSWORD"))
		}
		client = mqtt.NewClient(opts)
		tok := client.Connect()
		tok.Wait()
		<-limit
		if tok.Error() != nil {
			r.fail(tok.Error())
			return
		}
		defer client.Disconnect(200)
	}
	r.connected.Add(1)
	select {
	case ready <- true:
	case <-r.ctx.Done():
		return
	}
	encode := s.scheduled(r.cfg, false)
	topic := r.cfg.Prefix + "/" + s.Path
	for {
		select {
		case <-r.ctx.Done():
			return
		case f := <-frames:
			payload := encode(f.stamp, f.elapsed)
			ready <- true
			select {
			case <-f.gate:
			case <-r.ctx.Done():
				return
			}
			if r.ctx.Err() != nil {
				return
			}

			start := time.Now()
			f.starts <- start
			if client != nil {
				t := client.Publish(topic, 0, false, payload)
				if !t.WaitTimeout(4 * time.Second) {
					r.fail(fmt.Errorf("таймаут MQTT · %s", s.Key))
					return
				}
				if t.Error() != nil {
					r.fail(t.Error())
					return
				}
			}
			r.sent.Add(1)
		}
	}
}
func peak(a *atomic.Int64, v int64) {
	if v > a.Load() {
		a.Store(v)
	}
}
func (r *Run) execute(signals []Signal, broker string, rounds int) {
	u, err := url.Parse(broker)
	if r.cfg.session != nil || !r.cfg.Live || (err == nil && (u.Scheme == "tcp" || u.Scheme == "unix")) {
		r.runLanes(signals, u, rounds)
		return
	}
	var wg sync.WaitGroup
	defer func() {
		r.cancel()
		wg.Wait()
		r.mu.Lock()
		r.state = "stopped"
		r.mu.Unlock()
		close(r.done)
	}()
	n := len(signals)
	ready := make(chan bool, n)
	limit := make(chan struct{}, 8)
	queues := make([]chan frame, n)
	for i, s := range signals {
		queues[i] = make(chan frame)
		wg.Add(1)
		go r.worker(s, broker, i, queues[i], ready, limit, &wg)
	}
	for range n {
		select {
		case <-ready:
		case <-r.ctx.Done():
			return
		}
	}
	r.mu.Lock()
	r.state = "running"
	r.mu.Unlock()
	step := time.Duration(r.cfg.Period) * time.Millisecond
	epoch := time.Now().Add(5 * time.Millisecond)
	next := epoch
	starts := make(chan time.Time, n)
	for j := 0; rounds == 0 || j < rounds; j++ {
		f := frame{stamp(next), next.Sub(epoch).Seconds(), make(chan struct{}), starts}
		for _, q := range queues {
			select {
			case q <- f:
			case <-r.ctx.Done():
				return
			}
		}
		for range n {
			select {
			case <-ready:
			case <-r.ctx.Done():
				return
			}
		}
		if wait := time.Until(next); wait > 0 {
			select {
			case <-time.After(wait):
			case <-r.ctx.Done():
				return
			}
		}
		peak(&r.late, time.Since(next).Microseconds())
		r.elapsed.Store(next.Sub(epoch).Milliseconds())
		close(f.gate)
		r.ticks.Add(1)
		var first, last time.Time
		for range n {
			select {
			case t := <-starts:
				if first.IsZero() || t.Before(first) {
					first = t
				}
				if t.After(last) {
					last = t
				}
			case <-r.ctx.Done():
				return
			}
		}
		peak(&r.spread, last.Sub(first).Microseconds())
		if rounds > 0 && j == rounds-1 {
			for r.sent.Load() < int64(rounds*n) {
				select {
				case <-r.ctx.Done():
					return
				case <-time.After(time.Millisecond):
				}
			}
			return
		}
		next = next.Add(step)
		if behind := time.Since(next); behind >= 0 {
			skip := behind/step + 1
			r.missed.Add(int64(skip))
			next = next.Add(skip * step)
		}
	}
}
