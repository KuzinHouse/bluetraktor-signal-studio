package server

import (
	"syscall"
	"time"
	"unsafe"
)

var preciseTime = syscall.NewLazyDLL("kernel32.dll").NewProc("GetSystemTimePreciseAsFileTime")

func FrameNow() time.Time {
	var ft syscall.Filetime
	preciseTime.Call(uintptr(unsafe.Pointer(&ft)))
	return time.Unix(0, ft.Nanoseconds()).UTC()
}
