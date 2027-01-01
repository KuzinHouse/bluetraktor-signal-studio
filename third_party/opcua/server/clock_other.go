//go:build !windows

package server

import "time"

func FrameNow() time.Time { return time.Now() }
