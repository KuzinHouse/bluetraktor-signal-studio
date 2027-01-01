package main

import (
	"github.com/awcullen/opcua/server"
	"testing"
	"time"
)

func TestOPCClockNeverEarly(t *testing.T) {
	wait, release := opcClock(10 * time.Millisecond)
	defer release()
	if wait == nil {
		t.Skip("platform uses Go timer")
	}
	deadline := server.FrameNow().Add(3 * time.Millisecond)
	wait(deadline)
	if server.FrameNow().Before(deadline) {
		t.Fatal("clock woke before deadline")
	}
}
