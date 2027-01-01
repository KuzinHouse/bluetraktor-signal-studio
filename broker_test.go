package main

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"encoding/pem"
	mqtt "github.com/eclipse/paho.mqtt.golang"
	mochi "github.com/mochi-mqtt/server/v2"
	"github.com/mochi-mqtt/server/v2/hooks/auth"
	"github.com/mochi-mqtt/server/v2/listeners"
	"net"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestBrokerProfiles(t *testing.T) {
	fixture := httptest.NewTLSServer(nil)
	defer fixture.Close()
	ca := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: fixture.Certificate().Raw}))
	server := mochi.New(nil)
	defer server.Close()
	server.AddHook(new(auth.AllowHook), nil)
	endpoints := map[string]string{}
	for _, scheme := range []string{"tcp", "ssl", "ws", "wss"} {
		cfg := listeners.Config{ID: scheme, Address: "127.0.0.1:0"}
		if scheme == "ssl" || scheme == "wss" {
			cfg.TLSConfig = &tls.Config{Certificates: fixture.TLS.Certificates}
		}
		var l listeners.Listener
		path := ""
		if strings.HasPrefix(scheme, "ws") {
			tmp, e := net.Listen("tcp", cfg.Address)
			if e != nil {
				t.Fatal(e)
			}
			cfg.Address = tmp.Addr().String()
			tmp.Close()
			l = listeners.NewWebsocket(cfg)
			path = "/mqtt"
		} else {
			l = listeners.NewTCP(cfg)
		}
		if e := server.AddListener(l); e != nil {
			t.Fatal(e)
		}
		endpoints[scheme] = scheme + "://" + l.Address() + path
	}
	go server.Serve()
	sub := mqtt.NewClient(mqtt.NewClientOptions().AddBroker(endpoints["tcp"]).SetClientID("receipt").SetAutoReconnect(false))
	wait := func(tok mqtt.Token) {
		if !tok.WaitTimeout(time.Second*4) || tok.Error() != nil {
			t.Fatal(tok.Error())
		}
	}
	wait(sub.Connect())
	defer sub.Disconnect(100)
	ch := make(chan mqtt.Message, 200)
	wait(sub.Subscribe("plant/#", 2, func(_ mqtt.Client, m mqtt.Message) { ch <- m }))
	for _, scheme := range []string{"tcp", "ssl", "ws", "wss"} {
		for q := byte(0); q <= 2; q++ {
			p := &BrokerProfile{URL: endpoints[scheme], ClientID: "plant", Username: "tester", QoS: q, Retain: q == 2, KeepAlive: 30, Timeout: 4}
			if q == 0 {
				p.KeepAlive = 0
			}
			secrets := Credentials{Password: "private-test-marker"}
			if scheme == "ssl" || scheme == "wss" {
				secrets.CA = ca
			}
			opts, err := p.settings(secrets)
			if err != nil {
				t.Fatal(err)
			}
			cfg := Config{IDs: []string{models[0].ID}, Prefix: "plant/" + scheme, Mode: "normal", Live: true, Period: 100, Bundle: true, MQTT: p, session: opts}
			list, err := selectSignals(cfg)
			if err != nil {
				t.Fatal(err)
			}
			data, _ := json.Marshal(requestConfig{Config: cfg, Secrets: secrets})
			req := httptest.NewRequest("POST", "http://"+address+"/check-broker", bytes.NewReader(data))
			req.Header.Set("Content-Type", "application/json")
			res := httptest.NewRecorder()
			handler(res, req)
			if res.Code != 200 || len(ch) != 0 {
				t.Fatal(scheme, res.Code, res.Body.String())
			}
			r := newRun(cfg)
			r.execute(list, p.URL, 2)
			out, _ := json.Marshal(r.status())
			if bytes.Contains(out, []byte(secrets.Password)) || bytes.Contains(out, []byte("BEGIN CERTIFICATE")) || r.problem != "" || r.sent.Load() != int64(2*len(list)) {
				t.Fatal(scheme, q, r.problem)
			}
			counts := map[string]int{}
			for range 2 * len(list) {
				select {
				case m := <-ch:
					if m.Qos() != q || !json.Valid(m.Payload()) {
						t.Fatal("payload/QoS")
					}
					counts[m.Topic()]++
				case <-time.After(2 * time.Second):
					t.Fatal(scheme, q, "missing")
				}
			}
			for _, s := range list {
				if counts[cfg.Prefix+"/"+s.Path] != 2 {
					t.Fatal(counts)
				}
			}
			t.Logf("%s qos=%d messages=%d", scheme, q, 2*len(list))
		}
	}
}
func TestBrokerValidation(t *testing.T) {
	for _, uri := range []string{"udp://localhost:1883", "tcp://name:pwd@localhost:1883", "ssl://localhost:0", "tcp://localhost:65536", "tcp://localhost:1883/x", "ws://localhost:9001/?secret"} {
		if _, e := (BrokerProfile{URL: uri, Timeout: 3, ClientID: "test"}).settings(Credentials{}); e == nil {
			t.Fatal(uri)
		}
	}
	for _, root := range []string{"", "a/+", "a/#", "$SYS/a", "a/"} {
		if validRoot(root) {
			t.Fatal(root)
		}
	}
}
