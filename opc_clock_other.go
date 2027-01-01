//go:build !linux && !windows

package main

import "time"

func opcClock(time.Duration) (func(time.Time), func()) { return nil, func() {} }
