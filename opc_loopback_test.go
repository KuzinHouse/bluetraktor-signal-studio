package main

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strconv"
	"testing"
	"time"
)

// Opt-in. Never attaches to a running server, never accepts control requests.
func TestOPCLoopbackDeadline(t *testing.T) {
	frames := os.Getenv("UA_TEST_FRAMES")
	if frames == "" {
		t.Skip("set UA_TEST_FRAMES to run the independent Windows checker")
	}
	n, err := strconv.Atoi(frames)
	if err != nil || n < 1000 || n > 180000 {
		t.Fatal("expected 1000..180000 frames")
	}
	opts := opcOptions{Port: 4861, Period: 10, Mode: "normal"}
	for _, m := range models {
		opts.IDs = append(opts.IDs, m.ID)
	}
	for _, mode := range []string{"normal", "load", "drift", "eco", "pulse", "surge", "thermal", "unstable", "vibration"} {
		opts.Cycle = append(opts.Cycle, Stage{Mode: mode, Seconds: 1})
	}
	if opc != nil {
		t.Fatal("test requires unused OPC instance")
	}
	inst, err := startOPC(opts)
	if err != nil {
		t.Fatal(err)
	}
	opc = inst
	defer func() {
		inst.once.Do(func() { inst.srv.Close() })
		<-inst.done
		opc = nil
	}()
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/opcua" {
			http.NotFound(w, r)
			return
		}
		opcAPI(w, r)
	}))
	defer h.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(n)*10*time.Millisecond+45*time.Second)
	defer cancel()
	port := h.Listener.Addr().(*net.TCPAddr).Port
	cmd := exec.CommandContext(ctx, ".tools/bounded-check.exe", strconv.Itoa(port), frames, "4")
	cmd.Env = append(os.Environ(), "GOMAXPROCS=8", "GOGC=2000", "GOMEMLIMIT=384MiB")
	result, err := cmd.CombinedOutput()
	t.Logf("independent client\n%s", result)
	if err != nil {
		t.Fatal(err)
	}
}
