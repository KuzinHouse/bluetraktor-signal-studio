package main

import (
	"runtime"
	"syscall"
	"time"
)

// At short periods the clock has one sleeping OS thread. EINTR must never
// release a frame early. Keep the normal scheduling policy.
func opcClock(period time.Duration) (func(time.Time), func()) {
	if period > 20*time.Millisecond {
		return nil, func() {}
	}
	runtime.LockOSThread()
	return func(target time.Time) {
		for {
			left := time.Until(target)
			if left <= 0 {
				return
			}
			if left > 200*time.Microsecond {
				ts := syscall.NsecToTimespec((left - 150*time.Microsecond).Nanoseconds())
				if err := syscall.Nanosleep(&ts, nil); err != nil && err != syscall.EINTR {
					time.Sleep(left)
				}
			}
		}
	}, runtime.UnlockOSThread
}
