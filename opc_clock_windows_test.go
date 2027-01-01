package main

import (
	"testing"
	"time"
)

func TestOPCGuardBoundsAndRecovery(t *testing.T) {
	guard := nextOPCGuard(minOPCGuard, -20*time.Microsecond)
	if guard != 470*time.Microsecond {
		t.Fatalf("insufficient margin %v", guard)
	}
	guard = nextOPCGuard(guard, -time.Second)
	if guard != time.Millisecond {
		t.Fatalf("excessive margin %v", guard)
	}
	for range 150 {
		guard = nextOPCGuard(guard, 200*time.Microsecond)
	}
	if guard != minOPCGuard {
		t.Fatalf("margin after recovery %v", guard)
	}
}
