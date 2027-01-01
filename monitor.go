package main

import (
	"fmt"
	mqtt "github.com/eclipse/paho.mqtt.golang"
	"time"
)

// Observe only the configured demo paths, with a separate clean session.
func (r *Run) observe(broker string, list []Signal) {
	targets := map[string]byte{}
	for _, s := range list {
		targets[r.cfg.Prefix+"/"+s.Path] = 0
	}
	for r.ctx.Err() == nil {
		opts := mqtt.NewClientOptions().AddBroker(broker).SetClientID(fmt.Sprintf("obs%x", time.Now().UnixNano())).SetConnectTimeout(7 * time.Second).SetAutoReconnect(false)
		c := mqtt.NewClient(opts)
		t := c.Connect()
		t.Wait()
		if t.Error() == nil && r.ctx.Err() == nil {
			sub := c.SubscribeMultiple(targets, func(_ mqtt.Client, m mqtt.Message) {
				if m.Retained() || r.ctx.Err() != nil {
					return
				}
				r.mu.Lock()
				if r.observed == nil {
					r.observed = map[string]time.Time{}
				}
				r.observed[m.Topic()] = time.Now()
				r.mu.Unlock()
			})
			if sub.WaitTimeout(10*time.Second) && sub.Error() == nil {
				for c.IsConnectionOpen() && r.ctx.Err() == nil {
					select {
					case <-r.ctx.Done():
					case <-time.After(time.Second):
					}
				}
			}
		}
		c.Disconnect(100)
		select {
		case <-r.ctx.Done():
			return
		case <-time.After(3 * time.Second):
		}
	}
}
func (r *Run) recent() []string {
	out := []string{}
	for k, t := range r.observed {
		if time.Since(t) < max(5*time.Second, 3*time.Duration(r.cfg.Period)*time.Millisecond) {
			out = append(out, k)
		}
	}
	return out
}
