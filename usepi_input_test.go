package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestLocalUsepiInput(t *testing.T) {
	port, err := strconv.Atoi(os.Getenv("SG_USEPI_LAB"))
	if err != nil || port <= 0 || port > 65535 {
		t.Skip("dedicated local fixture only")
	}
	signals := allSignals(t)
	prefix := fmt.Sprintf("USEPI/SIM/lab%x", time.Now().UnixNano())
	var input strings.Builder
	for _, s := range signals {
		fmt.Fprintln(&input, prefix+"/"+s.Path)
	}
	cmd := exec.Command(".tools/parse-usepi", strconv.Itoa(port))
	cmd.Stdin = strings.NewReader(input.String())
	cmd.Stderr = os.Stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Process.Kill()
	scan := bufio.NewScanner(out)
	if !scan.Scan() || scan.Text() != "READY" {
		t.Fatal("USEPI connection failed")
	}
	cfg := Config{Prefix: prefix, Period: 10, Mode: "normal", Live: true}
	ticks := 100
	if os.Getenv("SG_CYCLE_TEST") == "1" {
		ticks = 1000
		for _, name := range []string{"normal", "load", "drift", "eco", "pulse", "surge", "thermal", "unstable", "vibration"} {
			cfg.Cycle = append(cfg.Cycle, Stage{name, 1})
		}
		t.Logf("cycle=%v ticks=%d", cfg.Cycle, ticks)
	}
	cfg.Bundle = os.Getenv("SG_LAB_BUNDLE") == "1"
	t.Logf("bundle=%t", cfg.Bundle)
	r := newRun(cfg)
	defer r.cancel()
	r.count = len(signals)
	r.execute(signals, labPublisher(strconv.Itoa(port)), ticks)
	t.Logf("models=%d channels=%d ticks=%d sent=%d missed=%d spreadUs=%d lateUs=%d err=%q", len(models), r.connected.Load(), r.ticks.Load(), r.sent.Load(), r.missed.Load(), r.spread.Load(), r.late.Load(), r.problem)
	t.Logf("completionUs=%d", r.completion.Load())
	t.Logf("lastStartUs=%d slotOverruns=%d", r.lastStart.Load(), r.overruns.Load())
	if r.ticks.Load() != int64(ticks) || r.problem != "" {
		cmd.Process.Kill()
		cmd.Wait()
		t.Fatal("publisher stopped before the last tick")
	}
	checked := 0
	rxFrames, rxLate := 0, 0
	for scan.Scan() {
		if strings.HasPrefix(scan.Text(), "RX ") {
			if _, e := fmt.Sscanf(scan.Text(), "RX frames=%d lateFrames=%d", &rxFrames, &rxLate); e != nil {
				t.Fatal(e)
			}
		}
		if strings.HasPrefix(scan.Text(), "PROBE ") {
			var tick int
			var value float64
			if _, err := fmt.Sscanf(scan.Text(), "PROBE %d %f", &tick, &value); err != nil || tick != checked*100+50 {
				t.Fatal("bad probe", scan.Text())
			}
			mode := cfg.Mode
			if idx, _ := phaseAt(cfg.Cycle, int64(tick*10)); idx >= 0 {
				mode = cfg.Cycle[idx].Mode
			}
			for _, s := range signals {
				if strings.HasSuffix(s.Path, "/P-101A/measurement/suctionPressure") {
					if s.sample(float64(tick)/100, mode) != value {
						t.Errorf("unexpected mode %s at tick %d", mode, tick)
					}
					checked++
				}
			}
			continue
		}
		t.Log(scan.Text())
	}
	t.Logf("mode probes verified=%d", checked)
	if scan.Err() != nil {
		t.Error(scan.Err())
	}
	if rxFrames != ticks || rxLate != 0 {
		t.Errorf("receiver cadence failed: %d/%d outside 10 ms", rxLate, rxFrames)
	}
	if checked != ticks/100 {
		t.Error("missing mode samples")
	}
	if err = cmd.Wait(); err != nil {
		t.Error(err)
	}
	if r.ticks.Load() != int64(ticks) || r.connected.Load() != 2117 || r.sent.Load() != int64(ticks*2117) || r.overruns.Load() != 0 || r.missed.Load() != 0 || r.spread.Load() >= 10000 || r.late.Load() >= 10000 || r.problem != "" {
		t.Error("source cadence failed")
	}
}

func labPublisher(port string) string {
	if path := os.Getenv("SG_FIXTURE_SOCKET"); strings.HasPrefix(path, "/tmp/sglab-") && strings.HasSuffix(path, "/mqtt.sock") {
		return "unix://" + path
	}
	return "tcp://127.0.0.1:" + port
}
