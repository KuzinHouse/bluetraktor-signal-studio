package main

import (
	"github.com/awcullen/opcua/server"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

// Sleep on a private high-resolution Windows timer. Only the short-period
// clock thread receives a temporary, non-realtime scheduling boost.
func opcClock(period time.Duration) (func(time.Time), func()) {
	if period > 20*time.Millisecond {
		return nil, func() {}
	}
	runtime.LockOSThread()
	dll := syscall.NewLazyDLL("kernel32.dll")
	create := dll.NewProc("CreateWaitableTimerExW")
	set := dll.NewProc("SetWaitableTimer")
	timer, _, _ := create.Call(0, 0, 2, 0x100002)
	thread, _, _ := dll.NewProc("GetCurrentThread").Call()
	priority := dll.NewProc("SetThreadPriority")
	old, _, _ := dll.NewProc("GetThreadPriority").Call(thread)
	boosted := false
	if old == 0 {
		ok, _, _ := priority.Call(thread, 1)
		boosted = ok != 0
	}
	release := func() {
		if boosted {
			priority.Call(thread, old)
		}
		if timer != 0 {
			syscall.CloseHandle(syscall.Handle(timer))
		}
		runtime.UnlockOSThread()
	}
	guard := minOPCGuard
	return func(target time.Time) {
		for {
			left := target.Sub(server.FrameNow())
			if left <= 0 || left > time.Second {
				return
			}
			if left <= guard {
				// A precise FILETIME call crosses the Go syscall boundary and
				// escapes its output buffer. Spin on monotonic time instead,
				// then recheck FILETIME before permitting the commit.
				until := time.Now().Add(left - 2*time.Microsecond)
				for time.Until(until) > 0 {
				}
				continue
			}
			sleep := left - guard
			if timer != 0 {
				due := -max(int64(1), sleep.Nanoseconds()/100)
				ok, _, _ := set.Call(timer, uintptr(unsafe.Pointer(&due)), 0, 0, 0, 0)
				if ok != 0 {
					if result, err := syscall.WaitForSingleObject(syscall.Handle(timer), 25); err == nil && result == syscall.WAIT_OBJECT_0 {
						guard = nextOPCGuard(guard, target.Sub(server.FrameNow()))
						continue
					}
				}
			}
			time.Sleep(sleep)
		}
	}, release
}

const minOPCGuard = 350 * time.Microsecond

// Absorb timer jitter in bursts. Decay by 5 us/tick once the timer
// catches up, and never busy-wait for more than 10% of a 10 ms cycle.
func nextOPCGuard(guard, remaining time.Duration) time.Duration {
	if remaining < 50*time.Microsecond {
		return min(time.Millisecond, guard+100*time.Microsecond-remaining)
	}
	return max(minOPCGuard, guard-5*time.Microsecond)
}
