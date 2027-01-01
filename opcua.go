package main

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/awcullen/opcua/server"
	"github.com/awcullen/opcua/ua"
)

const opcURI = "urn:localhost:BlueTraktor:SignalStudio"
const opcNS = "urn:bluetraktor:usepi:signals"

type opcOptions struct {
	opcSettings
	Password       string
	ClientCert     []byte
	Port, Period   int
	Mode           string
	IDs            []string
	Cycle          []Stage
	Secure, Follow bool
}
type opcStatus struct {
	Running                                                bool
	Endpoint, Mode, Error                                  string
	Namespace                                              uint16
	Count, Period, Port                                    int
	Frames, Skipped, Overruns, MaxDelayUs, PreparationLate int64
	Secure, Follow                                         bool
}
type opcInstance struct {
	cycle     []Stage
	initial   string
	settings  opcSettings
	since     time.Time
	cert      opcCert
	client    *opcCert
	temporary string
	paths     []Signal
	once      sync.Once
	srv       *server.Server
	done      chan struct{}
	status    atomic.Pointer[opcStatus]
}

var opcMu sync.Mutex
var opc *opcInstance

func identity(dir, host string) (string, string, error) {
	cert, key := filepath.Join(dir, "server.pem"), filepath.Join(dir, "server.key")
	if err := os.MkdirAll(filepath.Join(dir, "trusted"), 0700); err != nil {
		return "", "", err
	}
	if _, err := os.Stat(cert); !os.IsNotExist(err) {
		return cert, key, err
	}
	k, e := rsa.GenerateKey(rand.Reader, 3072)
	if e != nil {
		return "", "", e
	}
	serial, e := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if e != nil {
		return "", "", e
	}
	uri, _ := url.Parse(opcURI)
	tmpl := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: "Signal Studio", Organization: []string{"BlueTraktor"}}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().AddDate(3, 0, 0), BasicConstraintsValid: true, KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment | x509.KeyUsageDataEncipherment | x509.KeyUsageContentCommitment, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, IPAddresses: []net.IP{net.ParseIP(host)}, DNSNames: []string{"localhost"}, URIs: []*url.URL{uri}}
	der, e := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &k.PublicKey, k)
	if e != nil {
		return "", "", e
	}
	f, e := os.OpenFile(key, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return "", "", e
	}
	e = pem.Encode(f, &pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(k)})
	if closeErr := f.Close(); e == nil {
		e = closeErr
	}
	if e != nil {
		return "", "", e
	}
	return cert, key, os.WriteFile(cert, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0644)
}
func opcSample(s Signal, ts string, t float64, mode string, phase float64) any {
	if s.IRI == "" {
		return s.samplePhase(t, mode, phase)
	}
	v := s.heatValue(ts, t, mode)
	switch v.(type) {
	case float64, string, bool:
		return v
	}
	raw, _ := json.Marshal(v)
	return string(raw)
}
func opcTree(srv *server.Server, ns uint16, list []Signal, period int) ([]*server.VariableNode, error) {
	var nodes []server.Node
	folders := map[string]ua.NodeID{"": ua.ObjectIDObjectsFolder}
	refs := func(parent, typ ua.NodeID) []ua.Reference {
		return []ua.Reference{
			{ReferenceTypeID: ua.ReferenceTypeIDHasTypeDefinition, TargetID: ua.NewExpandedNodeID(typ)},
			{ReferenceTypeID: ua.ReferenceTypeIDOrganizes, IsInverse: true, TargetID: ua.NewExpandedNodeID(parent)},
		}
	}
	vars := make([]*server.VariableNode, len(list))
	now := time.Now().UTC()
	for i, s := range list {
		parts := strings.Split("USEPI/"+s.Path, "/")
		path := ""
		for _, part := range parts[:len(parts)-1] {
			parent := folders[path]
			path += "/" + part
			if _, ok := folders[path]; ok {
				continue
			}
			id := ua.NewNodeIDString(ns, "folder"+path)
			folders[path] = id
			nodes = append(nodes, server.NewObjectNode(srv, id, ua.NewQualifiedName(ns, part), ua.NewLocalizedText(part, ""), ua.LocalizedText{}, nil, refs(parent, ua.ObjectTypeIDFolderType), 0))
		}
		name := parts[len(parts)-1]
		initial := opcSample(s, stamp(now), 0, "normal", s.phase())
		var dt ua.NodeID = ua.DataTypeIDDouble
		switch initial.(type) {
		case string:
			dt = ua.DataTypeIDString
		case bool:
			dt = ua.DataTypeIDBoolean
		}
		desc := s.Label
		if s.Unit != "" {
			desc += " [" + s.Unit + "]"
		}
		v := server.NewVariableNode(srv, ua.NewNodeIDString(ns, s.Path), ua.NewQualifiedName(ns, name), ua.NewLocalizedText(name, ""), ua.NewLocalizedText(desc, "ru"), nil, refs(folders[path], ua.VariableTypeIDBaseDataVariableType), ua.NewDataValue(initial, ua.BadWaitingForInitialData, now, 0, now, 0), dt, -1, nil, ua.AccessLevelsCurrentRead, float64(period), false, nil)
		nodes = append(nodes, v)
		vars[i] = v
	}
	return vars, srv.NamespaceManager().AddNodes(nodes...)
}

func startOPC(o opcOptions) (*opcInstance, error) {
	if e := o.normalize(); e != nil {
		return nil, e
	}
	if o.Port < 1024 || o.Port > 65535 {
		return nil, fmt.Errorf("Порт от 1024 до 65535")
	}
	cfg := Config{IDs: o.IDs, Period: o.Period, Mode: o.Mode, Cycle: o.Cycle, Prefix: "USEPI/SIM/opc"}
	var run *Run
	if o.Follow {
		guard.Lock()
		run = active
		guard.Unlock()
		if run == nil || run.ctx.Err() != nil || run.ticks.Load() == 0 {
			return nil, fmt.Errorf("Сначала запустите генератор")
		}
		cfg.IDs = run.cfg.IDs
		cfg.Period = run.cfg.Period
		cfg.Mode = run.cfg.Mode
		cfg.Cycle = run.cfg.Cycle
	}
	list, e := selectSignals(cfg)
	if e != nil {
		return nil, e
	}
	if o.Follow {
		o.Scope = "follow"
	} else if len(cfg.IDs) == len(models) {
		o.Scope = "all"
	} else {
		o.Scope = "picked"
	}
	ln, e := net.Listen("tcp4", fmt.Sprintf("%s:%d", o.Host, o.Port))
	if e != nil {
		return nil, e
	}
	ok := false
	defer func() {
		if !ok {
			ln.Close()
		}
	}()
	public, dir, cert, key, e := opcPublic(o.Host)
	if e != nil {
		return nil, e
	}
	trusted := filepath.Join(dir, "trusted")
	var pin []byte
	var client *opcCert
	var temp string
	if len(o.ClientCert) > 0 {
		c, e := parsePublic(o.ClientCert)
		if e != nil {
			return nil, e
		}
		pin = c.Raw
		info := certSummary(c)
		client = &info
		f, e := os.CreateTemp("", "signalstudio-client-*.der")
		if e != nil {
			return nil, e
		}
		temp = f.Name()
		defer func() {
			if !ok {
				os.Remove(temp)
			}
		}()
		_, e = f.Write(c.Raw)
		ce := f.Close()
		if e != nil {
			return nil, e
		}
		if ce != nil {
			return nil, ce
		}
		trusted = temp
	}
	endpoint := "opc.tcp://" + ln.Addr().String() + "/" + o.Path
	opts := o.serverOptions(trusted)
	if len(pin) > 0 {
		opts = append(opts, server.WithClientPin(pin))
	}
	srv, e := server.New(ua.ApplicationDescription{ApplicationURI: opcURI, ProductURI: opcNS, ApplicationName: ua.NewLocalizedText(o.Name, ""), ApplicationType: ua.ApplicationTypeServer}, cert, key, endpoint, opts...)
	if e != nil {
		return nil, e
	}
	ns := srv.NamespaceManager().Add(opcNS)
	vs, e := opcTree(srv, ns, list, max(o.SampleMs, cfg.Period))
	if e != nil {
		srv.Close()
		return nil, e
	}
	st := opcStatus{Running: true, Endpoint: endpoint, Namespace: ns, Count: len(list), Period: cfg.Period, Port: o.Port, Secure: o.Secure, Follow: o.Follow}
	inst := &opcInstance{cycle: cfg.Cycle, initial: cfg.Mode, since: time.Now().UTC(), cert: certSummary(public), settings: o.opcSettings, temporary: temp, client: client, paths: list, srv: srv, done: make(chan struct{})}
	inst.status.Store(&st)
	ok = true
	var frames *server.FrameSource
	if run == nil {
		frames = server.BindFrames(vs, time.Duration(cfg.Period)*time.Millisecond)
	}
	go inst.serve(ln, st, run, cfg, list, vs, frames)
	return inst, nil
}
func (inst *opcInstance) serve(ln net.Listener, st opcStatus, run *Run, cfg Config, list []Signal, vs []*server.VariableNode, frames *server.FrameSource) {
	defer close(inst.done)
	if inst.temporary != "" {
		defer os.Remove(inst.temporary)
	}
	defer func() { st.Running = false; inst.status.Store(&st) }()
	end := make(chan error, 1)
	go func() { end <- inst.srv.ServeListener(ln) }()
	step := time.Duration(cfg.Period) * time.Millisecond
	phases := make([]float64, len(list))
	for i, s := range list {
		phases[i] = s.phase()
	}
	epoch := server.FrameNow()
	if frames != nil {
		wait, release := opcClock(step)
		defer release()
		timer := time.NewTimer(time.Hour)
		defer timer.Stop()
		stop := make(chan struct{})
		defer close(stop)
		ready := prepareOPC(stop, cfg, list, phases, epoch)
		for batch := range ready {
			target, mode, values := batch.target, batch.mode, batch.values
			if batch.built.Sub(target) >= step {
				st.PreparationLate++
			}
			if wait != nil {
				wait(target)
				select {
				case e := <-end:
					if e != nil && e != ua.BadServerHalted {
						st.Error = e.Error()
					}
					return
				default:
				}
			} else {
				timer.Reset(max(0, time.Until(target)))
				select {
				case e := <-end:
					if e != nil && e != ua.BadServerHalted {
						st.Error = e.Error()
					}
					return
				case <-timer.C:
				}
			}
			if wait != nil && server.FrameNow().Before(target) {
				st.Error = "Системные часы переведены назад"
				inst.once.Do(func() { inst.srv.Close() })
				<-end
				return
			}
			frames.Commit(values, target.UTC())
			delay := server.FrameNow().Sub(target)
			if delay >= step {
				st.Overruns++
			}
			st.MaxDelayUs = max(st.MaxDelayUs, delay.Microseconds())
			st.Mode = mode
			st.Frames++
			snap := st
			inst.status.Store(&snap)
		}
	}
	// A followed run owns its clock. Never invent samples between its ticks.
	timer := time.NewTicker(min(step/3, 20*time.Millisecond))
	defer timer.Stop()
	last := int64(-1)
	for {
		if run.ctx.Err() != nil {
			st.Error = "Сеанс генератора завершён"
			inst.once.Do(func() { inst.srv.Close() })
			<-end
			return
		}
		frame := run.elapsed.Load() / int64(cfg.Period)
		if frame > last {
			if last >= 0 {
				st.Skipped += frame - last - 1
			}
			last = frame
			ms := frame * int64(cfg.Period)
			mode := cfg.Mode
			if len(cfg.Cycle) > 0 {
				mode = cfg.Cycle[cfg.stageIndex(ms)].Mode
			}
			now := time.Now().UTC()
			ts := stamp(now)
			for i, s := range list {
				vs[i].SetValue(ua.NewDataValue(opcSample(s, ts, float64(ms)/1000, mode, phases[i]), ua.Good, now, 0, now, 0))
			}
			st.Mode = mode
			st.Frames++
			snap := st
			inst.status.Store(&snap)
		}
		select {
		case e := <-end:
			if e != nil && e != ua.BadServerHalted {
				st.Error = e.Error()
			}
			return
		case <-timer.C:
		}
	}
}
func opcAPI(w http.ResponseWriter, r *http.Request) {
	opcMu.Lock()
	defer opcMu.Unlock()
	if opcInfo(w, r) {
		return
	}
	if r.Method == "GET" && r.URL.Query().Get("nodes") == "1" {
		if opc == nil || !opc.status.Load().Running {
			http.Error(w, "Сервер остановлен", 409)
			return
		}
		ns := opc.status.Load().Namespace
		type tag struct{ NodeID, Label, Unit, Path string }
		tags := make([]tag, len(opc.paths))
		for i, s := range opc.paths {
			tags[i] = tag{fmt.Sprintf("ns=%d;s=%s", ns, s.Path), s.Label, s.Unit, s.Path}
		}
		w.Header().Set("Content-Disposition", "attachment; filename=usepi-nodes.json")
		json.NewEncoder(w).Encode(tags)
		return
	}
	if r.Method == http.MethodPost && r.Header.Get("Content-Type") == "application/json" {
		var cmd struct {
			Action string
			opcOptions
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&cmd) != nil {
			http.Error(w, "JSON", 400)
			return
		}
		switch cmd.Action {
		case "start":
			if opc != nil && opc.status.Load().Running {
				http.Error(w, "Сервер уже работает", 409)
				return
			}
			next, e := startOPC(cmd.opcOptions)
			if e != nil {
				http.Error(w, e.Error(), 400)
				return
			}
			opc = next
		case "stop":
			if opc != nil && opc.status.Load().Running {
				opc.once.Do(func() { opc.srv.Close() })
				select {
				case <-opc.done:
				case <-time.After(2 * time.Second):
				}
			}
		default:
			http.Error(w, "Команда", 400)
			return
		}
	} else if r.Method != http.MethodGet {
		http.Error(w, "POST JSON", 405)
		return
	}
	if opc == nil {
		json.NewEncoder(w).Encode(opcStatus{})
		return
	}
	state := opcRuntime{Cycle: opc.cycle, InitialMode: opc.initial, opcStatus: *opc.status.Load(), Settings: opc.settings, Since: opc.since, Certificate: opc.cert, Client: opc.client}
	if state.Running {
		state.Sessions = opc.srv.SessionManager().Len()
		state.Subscriptions = opc.srv.SubscriptionManager().Len()
	}
	json.NewEncoder(w).Encode(state)
}
