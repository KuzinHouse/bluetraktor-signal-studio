package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	mqtt "github.com/eclipse/paho.mqtt.golang"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Secrets exist only in the request and session, never in the public Run config.
type BrokerProfile struct {
	URL, ClientID, Username string
	QoS                     byte
	Retain                  bool
	KeepAlive, Timeout      int
}
type Credentials struct{ Password, CA, Cert, Key string }
type requestConfig struct {
	Config
	Secrets Credentials
}
type connectionSettings struct {
	BrokerProfile
	password string
	tls      *tls.Config
}

var clientName = regexp.MustCompile("^[a-zA-Z0-9_-]{1,48}$")

func (p BrokerProfile) settings(s Credentials) (*connectionSettings, error) {
	u, e := url.Parse(p.URL)
	if e != nil || u.User != nil || u.Hostname() == "" || u.Fragment != "" || u.RawQuery != "" || u.Opaque != "" {
		return nil, fmt.Errorf("Укажите адрес без пароля, параметров и фрагмента")
	}
	port, e := strconv.Atoi(u.Port())
	if e != nil || port < 1 || port > 65535 {
		return nil, fmt.Errorf("Нужен порт 1–65535")
	}
	switch u.Scheme {
	case "tcp", "ssl":
		if u.Path != "" {
			return nil, fmt.Errorf("Путь поддерживается только для WebSocket")
		}
	case "ws", "wss":
	default:
		return nil, fmt.Errorf("Выберите TCP, TLS, WS или WSS")
	}
	if !clientName.MatchString(p.ClientID) || p.QoS > 2 || p.Timeout < 1 || p.Timeout > 120 || p.KeepAlive < 0 || p.KeepAlive > 65535 || len(p.Username) > 65535 || len(s.Password) > 65535 || strings.ContainsRune(p.Username, 0) || s.Password != "" && p.Username == "" {
		return nil, fmt.Errorf("Проверьте Client ID, логин, QoS и таймауты")
	}
	c := &connectionSettings{BrokerProfile: p, password: s.Password}
	if u.Scheme == "ssl" || u.Scheme == "wss" {
		cfg := &tls.Config{MinVersion: tls.VersionTLS12, ServerName: u.Hostname()}
		if s.CA != "" {
			cfg.RootCAs = x509.NewCertPool()
			if !cfg.RootCAs.AppendCertsFromPEM([]byte(s.CA)) {
				return nil, fmt.Errorf("Неверный сертификат CA в PEM")
			}
		}
		if s.Cert != "" || s.Key != "" {
			pair, err := tls.X509KeyPair([]byte(s.Cert), []byte(s.Key))
			if err != nil {
				return nil, fmt.Errorf("Проверьте клиентский сертификат и закрытый ключ PEM")
			}
			cfg.Certificates = []tls.Certificate{pair}
		}
		c.tls = cfg
	} else if s.CA+s.Cert+s.Key != "" {
		return nil, fmt.Errorf("Для сертификатов выберите TLS или WSS")
	}
	return c, nil
}
func (c *connectionSettings) timeout() time.Duration { return time.Duration(c.Timeout) * time.Second }
func (c *connectionSettings) fast() bool {
	return strings.HasPrefix(c.URL, "tcp://") && c.QoS == 0 && !c.Retain && c.KeepAlive == 0
}
func (c *connectionSettings) open(ctx context.Context, id int, lost func(error)) (mqtt.Client, error) {
	name := fmt.Sprintf("%s-%d", c.ClientID, id)
	if id < 0 {
		name = fmt.Sprintf("%s-test-%x", c.ClientID, time.Now().UnixNano())
	}
	opts := mqtt.NewClientOptions().AddBroker(c.URL).SetProtocolVersion(4).SetClientID(name).SetCleanSession(true).SetAutoReconnect(false).SetConnectRetry(false).SetKeepAlive(time.Duration(c.KeepAlive) * time.Second).SetConnectTimeout(c.timeout()).SetWriteTimeout(c.timeout()).SetPingTimeout(c.timeout())
	if c.Username != "" {
		opts.SetUsername(c.Username).SetPassword(c.password)
	}
	if c.tls != nil {
		opts.SetTLSConfig(c.tls.Clone())
	}
	if lost != nil {
		opts.SetConnectionLostHandler(func(_ mqtt.Client, err error) { lost(err) })
	}
	client := mqtt.NewClient(opts)
	t := client.Connect()
	select {
	case <-t.Done():
		if err := t.Error(); err != nil {
			return nil, err
		}
		return client, nil
	case <-ctx.Done():
		go func() {
			t.Wait()
			if t.Error() == nil {
				client.Disconnect(0)
			}
		}()
		return nil, ctx.Err()
	}
}
func checkBroker(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" || r.Header.Get("Content-Type") != "application/json" {
		http.Error(w, "POST JSON", 405)
		return
	}
	var req requestConfig
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req) != nil || req.MQTT == nil {
		http.Error(w, "Проверьте настройки", 400)
		return
	}
	c, err := req.MQTT.settings(req.Secrets)
	if err == nil {
		ctx, cancel := context.WithTimeout(r.Context(), c.timeout())
		defer cancel()
		var client mqtt.Client
		client, err = c.open(ctx, -1, nil)
		if err == nil {
			client.Disconnect(100)
			json.NewEncoder(w).Encode(map[string]bool{"ok": true})
			return
		}
	}
	http.Error(w, err.Error(), 400)
}
func validRoot(s string) bool {
	return s != "" && len(s) <= 512 && !strings.ContainsAny(s, "+#\x00\r\n") && !strings.HasSuffix(s, "/") && !strings.HasPrefix(s, "$")
}
func (l *lane) sendProfile(ctx context.Context, p *connectionSettings) error {
	for i, data := range l.payloads {
		l.tokens[i] = l.client.Publish(string(l.names[i][2:]), p.QoS, p.Retain, data)
	}
	ctx, cancel := context.WithTimeout(ctx, p.timeout())
	defer cancel()
	for _, t := range l.tokens {
		select {
		case <-t.Done():
			if err := t.Error(); err != nil {
				return err
			}
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}
