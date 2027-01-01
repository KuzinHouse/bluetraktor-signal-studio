//go:build !windows

package main

import "time"

func FrameNow() time.Time { return time.Now() }
