package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/gopcua/opcua"
	"github.com/gopcua/opcua/ua"
	"net/http"
	"os"
	"slices"
	"strconv"
	"time"
)

func must(e error) {
	if e != nil {
		panic(e)
	}
}

const step = 10 * time.Millisecond
const queueDepth = 1024

func main() {
	base := "http://127.0.0.1:" + os.Args[1] + "/opcua"
	count, err := strconv.Atoi(os.Args[2])
	must(err)
	get := func(s string, v any) {
		r, e := http.Get(base + s)
		must(e)
		defer r.Body.Close()
		must(json.NewDecoder(r.Body).Decode(v))
	}
	var st struct {
		Endpoint                              string
		Namespace                             uint16
		Period                                int
		Frames, Skipped, Overruns, MaxDelayUs int64
		Mode                                  string
	}
	get("", &st)
	var nodes []struct{ Path string }
	get("?nodes=1", &nodes)
	if len(nodes) != 2117 || st.Period != 10 || count < 1 {
		panic("wrong configuration")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(count)*step+30*time.Second)
	defer cancel()
	eps, e := opcua.GetEndpoints(ctx, st.Endpoint)
	must(e)
	ep, e := opcua.SelectEndpoint(eps, "None", ua.MessageSecurityModeNone)
	must(e)
	ch := make(chan delivery, 1024)
	paths := map[string]bool{}
	lanes := 4
	if len(os.Args) > 3 {
		lanes, err = strconv.Atoi(os.Args[3])
		must(err)
	}
	if lanes < 1 || lanes > 8 {
		panic("1 to 8 sessions")
	}
	streams := make([]stream, lanes)
	report := func() {
		for lane, s := range streams {
			fmt.Printf("lane=%d ready=%d/%d samples=%d nextSeq=%d pending=%d\n", lane, s.ready, s.end-s.start, s.received, s.next, len(s.pending))
		}
	}
	defer report()
	for lane := 0; lane < lanes; lane++ {
		c, e := opcua.NewClient(st.Endpoint, opcua.SecurityFromEndpoint(ep, ua.UserTokenTypeAnonymous), opcua.AuthAnonymous(), opcua.AutoReconnect(false))
		must(e)
		must(c.Connect(ctx))
		defer c.Close(context.Background())

		// Allow two full lane frames to catch up, without a single delayed
		// Publish generating a huge decode burst on the receiving side.
		batchLimit := 2 * ((len(nodes) + lanes - 1) / lanes)
		sub, e := request[*ua.CreateSubscriptionResponse](ctx, c, &ua.CreateSubscriptionRequest{RequestedPublishingInterval: 10, RequestedLifetimeCount: 3000, RequestedMaxKeepAliveCount: 50, PublishingEnabled: true, MaxNotificationsPerPublish: uint32(batchLimit)})
		must(e)
		if sub.SubscriptionID == 0 || sub.RevisedPublishingInterval != 10 {
			panic("bad subscription")
		}
		for range 3 {
			go publish(ctx, c, lane, sub.SubscriptionID, ch)
		}
		var items []*ua.MonitoredItemCreateRequest
		end := (lane + 1) * len(nodes) / lanes
		for i := lane * len(nodes) / lanes; i < end; i++ {
			n := nodes[i]
			if paths[n.Path] || n.Path == "" {
				panic("duplicate path")
			}
			paths[n.Path] = true
			r := opcua.NewMonitoredItemCreateRequestWithDefaults(ua.NewStringNodeID(st.Namespace, n.Path), ua.AttributeIDValue, uint32(i))
			p := r.RequestedParameters
			p.QueueSize = queueDepth
			p.SamplingInterval = 10
			p.DiscardOldest = true
			p.Filter = ua.NewExtensionObject(&ua.DataChangeFilter{Trigger: ua.DataChangeTriggerStatusValueTimestamp})
			items = append(items, r)
			if len(items) == 100 || i == end-1 {
				resp, e := request[*ua.CreateMonitoredItemsResponse](ctx, c, &ua.CreateMonitoredItemsRequest{SubscriptionID: sub.SubscriptionID, TimestampsToReturn: ua.TimestampsToReturnBoth, ItemsToCreate: items})
				must(e)
				if len(resp.Results) != len(items) {
					panic("missing monitor results")
				}
				for _, res := range resp.Results {
					if res.StatusCode != ua.StatusOK || res.RevisedSamplingInterval != 10 || res.RevisedQueueSize < queueDepth {
						panic(fmt.Sprint(res))
					}
				}
				items = nil
			}
		}
		streams[lane] = stream{start: lane * len(nodes) / lanes, end: end, next: 1, last: time.Now(), pending: make(map[uint32]delivery)}
	}
	defer cancel()
	fmt.Println("registered", len(nodes), "sessions", lanes)

	start := time.Time{}
	seen := make([]bool, len(nodes))
	ready := 0
	setup := time.Now()
	watch := time.NewTicker(200 * time.Millisecond)
	defer watch.Stop()
	last := make([]time.Time, len(nodes))
	remaining := len(nodes)
	late, wire, missing, dup, received := 0, 0, 0, 0, 0
	var maxServer, maxClient time.Duration
	arrivals := make([]time.Duration, count)
	commits := make([]time.Duration, count)
	modes := map[string]bool{}
	ticker := time.NewTicker(150 * time.Millisecond)
	defer ticker.Stop()
	get("", &st)
	before := st
	status := make(chan string, 16)
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				snap := before
				get("", &snap)
				select {
				case status <- snap.Mode:
				case <-ctx.Done():
					return
				}
			}
		}
	}()

	for remaining > 0 {
		select {
		case <-ctx.Done():
			panic(fmt.Sprint("timeout ", remaining, " ", received))
		case mode := <-status:
			modes[mode] = true
		case <-watch.C:
			for lane, l := range streams {
				if time.Since(l.last) > 2*time.Second && !l.warned {
					fmt.Printf("stall lane=%d next=%d gap=%v\n", lane, l.next, time.Since(l.last))
					streams[lane].warned = true
				}
				if time.Since(l.last) > 10*time.Second {
					panic(fmt.Sprintf("stalled lane=%d nextSeq=%d ready=%d", lane, l.next, l.ready))
				}
			}
			if ready < len(nodes) && time.Since(setup) > 3*time.Second {
				panic("incomplete initial snapshot")
			}
		case msg := <-ch:
			lane := &streams[msg.lane]
			lane.accept(msg)
			for lane.pending[lane.next].data != nil {
				packet := lane.pending[lane.next]
				delete(lane.pending, lane.next)
				lane.next++
				lane.last = time.Now()
				lane.warned = false
				for _, ext := range packet.data.NotificationData {
					d, ok := ext.Value.(*ua.DataChangeNotification)
					if !ok {
						panic(fmt.Sprintf("unexpected %T", ext.Value))
					}
					now := FrameNow()
					for _, m := range d.MonitoredItems {
						i := int(m.ClientHandle)
						if i < lane.start || i >= lane.end {
							panic("invalid lane handle")
						}
						v := m.Value
						if v.Status != 0 || v.Value == nil || v.SourceTimestamp.IsZero() || v.ServerTimestamp.IsZero() {
							panic(fmt.Sprint("invalid sample ", v.Status))
						}
						t := v.SourceTimestamp
						if !seen[i] {
							seen[i] = true
							ready++
							lane.ready++
						}
						if start.IsZero() {
							if ready < len(nodes) {
								continue
							}
							start = t.Add(20 * step)
							fmt.Println("all nodes ready", time.Since(setup))
							clear(modes)
						}
						if t.Before(start) {
							continue
						}
						idx := int(t.Sub(start) / step)
						if t.Sub(start)%step != 0 {
							panic("source interval")
						}

						if idx >= count && !last[i].IsZero() && !last[i].Before(start.Add(time.Duration(count-1)*step)) {
							continue
						}
						prev := -1
						if !last[i].IsZero() {
							prev = int(last[i].Sub(start) / step)
						}
						if idx <= prev {
							dup++
							continue
						}
						missing += min(count, idx) - prev - 1
						last[i] = t
						if idx >= count-1 {
							remaining--
						}
						if idx >= count {
							continue
						}
						received++
						lane.received++
						ds, dc := v.ServerTimestamp.Sub(t), now.Sub(t)
						arrivals[idx] = max(arrivals[idx], dc)
						commits[idx] = max(commits[idx], ds)
						maxServer = max(maxServer, ds)
						maxClient = max(maxClient, dc)
						if ds < 0 || dc < ds {
							panic(fmt.Sprintf("clock skew server=%v client=%v t=%v commit=%v receipt=%v", ds, dc, t, v.ServerTimestamp, now))
						}
						if ds >= step {
							late++
						}
						if dc >= step {
							wire++
						}
					}
				}
			}
		}
	}
	get("", &st)
	for _, metric := range []struct {
		name  string
		times []time.Duration
	}{{"commit", commits}, {"complete", arrivals}} {
		n := 0
		for _, v := range metric.times {
			if v >= step {
				n++
			}
		}
		slices.Sort(metric.times)
		fmt.Printf("%s lateFrames=%d p50=%s p99=%s p999=%s max=%s\n", metric.name, n, metric.times[count/2], metric.times[(count-1)*99/100], metric.times[(count-1)*999/1000], metric.times[count-1])
	}
	fmt.Printf("frames=%d received=%d missing=%d duplicates=%d serverLateValues=%d serverMax=%s clientLateValues=%d clientMax=%s skippedDelta=%d overrunDelta=%d modes=%v\n", count, received, missing, dup, late, maxServer, wire, maxClient, st.Skipped-before.Skipped, st.Overruns-before.Overruns, modes)
	if missing+dup+late+wire != 0 || received != count*len(nodes) || count >= 950 && len(modes) != 9 || st.Overruns != before.Overruns || st.Skipped != before.Skipped {
		panic("timing target not met")
	}
}
