package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed index.html
var page []byte
var address = "127.0.0.1:8712"
var guard sync.Mutex
var active *Run
var prefix = regexp.MustCompile("^USEPI/SIM/[a-zA-Z0-9_-]{1,48}$")

func selectSignals(c Config) ([]Signal, error) {
	if c.Period < 10 || c.Period > 86400000 || (c.MQTT == nil && !prefix.MatchString(c.Prefix) && c.Prefix != "USEPI" || c.MQTT != nil && !validRoot(c.Prefix)) || !c.validSchedule() {
		return nil, fmt.Errorf("Проверьте период, ветку и сценарий. Цикл содержит 2–24 этапа по 1–86 400 с, не короче периода публикации.")
	}
	ids := map[string]bool{}
	for _, id := range c.IDs {
		ids[id] = true
	}
	var out []Signal
	seen := map[string]bool{}
	for _, m := range models {
		if ids[m.ID] {
			for _, s := range m.Signals {
				if c.MQTT == nil && c.Prefix == "USEPI" && (s.IRI == "" || (s.Path != "HTS-001/TE-101/temperature" && s.Path != "HTS-001/TE-102/temperature")) {
					return nil, fmt.Errorf("Прямое подключение доступно только для двух синтетических температур HTS-001")
				}
				if !seen[s.Path] {
					seen[s.Path] = true
					out = append(out, s)
				}
			}
			delete(ids, m.ID)
		}
	}
	if len(out) == 0 || len(ids) > 0 {
		return nil, fmt.Errorf("Выберите модели из каталога")
	}
	return out, nil
}
func handler(w http.ResponseWriter, r *http.Request) {
	if r.Host != address || r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+address {
		http.Error(w, "origin", 403)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Content-Type", "application/json")
	broker := os.Getenv("SG_BROKER")
	if broker == "" {
		broker = "tcp://demo.blue-traktor.com:1883"
	}
	defaultBroker := broker
	if servePWA(w, r) {
		return
	}
	switch r.URL.Path {
	case "/":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(page)
		return
	case "/opcua":
		opcAPI(w, r)
		return
	case "/check-broker":
		checkBroker(w, r)
		return
	case "/catalog":
		w.Write(raw)
		return
	case "/preview":
		for _, m := range models {
			if m.ID == r.URL.Query().Get("id") {
				var t float64
				fmt.Sscan(r.URL.Query().Get("t"), &t)
				if !(t >= 0 && t < 1e9) {
					t = 0
				}
				now := stamp(time.Now())
				out := []json.RawMessage{}
				for _, s := range m.Signals {
					out = append(out, s.packet(now, t, r.URL.Query().Get("mode")))
				}
				json.NewEncoder(w).Encode(out)
				return
			}
		}
		http.NotFound(w, r)
		return
	}
	guard.Lock()
	defer guard.Unlock()
	if r.URL.Path != "/status" {
		if r.Method != "POST" || r.Header.Get("Content-Type") != "application/json" {
			http.Error(w, "POST JSON", 405)
			return
		}
		switch r.URL.Path {
		case "/stop":
			if active != nil {
				active.cancel()
			}
		case "/start":
			if active != nil {
				select {
				case <-active.done:
				default:
					http.Error(w, "Сеанс ещё активен", 409)
					return
				}
			}
			var req requestConfig
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req) != nil {
				http.Error(w, "JSON", 400)
				return
			}
			cfg := req.Config
			if cfg.MQTT != nil {
				settings, err := cfg.MQTT.settings(req.Secrets)
				if err != nil {
					http.Error(w, err.Error(), 400)
					return
				}
				u, _ := url.Parse(settings.URL)
				if strings.EqualFold(strings.TrimSuffix(u.Hostname(), "."), "demo.blue-traktor.com") && (!prefix.MatchString(cfg.Prefix) || settings.Retain) {
					http.Error(w, "Для демо используйте USEPI/SIM/имя без Retain", 400)
					return
				}
				cfg.session = settings
				broker = settings.URL
			}
			list, err := selectSignals(cfg)
			if err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			active = newRun(cfg)
			active.count = len(list)
			if cfg.MQTT == nil && cfg.Prefix == "USEPI" && broker != "tcp://demo.blue-traktor.com:1883" {
				active.cancel()
				close(active.done)
				active = nil
				http.Error(w, "Режим стенда доступен только на демо", 400)
				return
			}
			go func(run *Run) {
				if cfg.MQTT == nil && cfg.Prefix == "USEPI" {
					if err := run.checkStand(broker, list); err != nil {
						run.fail(err)
						run.mu.Lock()
						run.state = "stopped"
						run.mu.Unlock()
						close(run.done)
						return
					}
				}
				if cfg.MQTT == nil && cfg.Live && broker == "tcp://demo.blue-traktor.com:1883" && len(list) <= 64 {
					go run.observe(broker, list)
				}
				run.execute(list, broker, 0)
				run.mu.Lock()
				run.cfg.session = nil
				run.mu.Unlock()
			}(active)
		default:
			http.NotFound(w, r)
			return
		}
	}
	var state any
	if active != nil {
		state = active.status()
		if active.cfg.MQTT != nil {
			broker = active.cfg.MQTT.URL
		}
	}
	json.NewEncoder(w).Encode(map[string]any{"run": state, "broker": broker, "defaultBroker": defaultBroker})
}
func main() {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println("Signal Studio Supply", version)
		return
	}
	if len(os.Args) == 3 && os.Args[1] == "--port" {
		port, e := strconv.Atoi(os.Args[2])
		if e != nil || port < 1024 || port > 65535 {
			fmt.Println("Порт от 1024 до 65535")
			return
		}
		address = "127.0.0.1:" + strconv.Itoa(port)
	}
	if len(os.Args) == 2 && os.Args[1] == "--lab-panel" {
		address = "127.0.0.1:8713"
	}
	fmt.Printf("BlueTraktor Signal Studio   http://%s   Ctrl+C to exit\n", address)
	if len(os.Args) == 1 {
		go func() {
			time.Sleep(650 * time.Millisecond)
			exec.Command("rundll32", "url.dll,FileProtocolHandler", "http://127.0.0.1:8712").Start()
		}()
	}
	server := http.Server{Addr: address, Handler: http.HandlerFunc(handler), ReadHeaderTimeout: 5 * time.Second}
	fmt.Println(server.ListenAndServe())
}
