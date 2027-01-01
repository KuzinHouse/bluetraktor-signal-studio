package main

import (
	"io"
	"net"
	"syscall"
	"unsafe"
)

// Keep a worker on the Go scheduler for the fast nonblocking socket write.
// RawConn protects the descriptor and handles readiness and deadlines.
func dedicatedWriter(conn net.Conn) func([]byte) error {
	c, ok := conn.(syscall.Conn)
	if !ok {
		return normalWrite(conn)
	}
	rc, err := c.SyscallConn()
	if err != nil {
		return normalWrite(conn)
	}
	var data []byte
	var failure error
	write := func(fd uintptr) bool {
		for len(data) > 0 {
			n, _, errno := syscall.RawSyscall(syscall.SYS_WRITE, fd, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)))
			switch errno {
			case 0:
				if n == 0 {
					failure = io.ErrShortWrite
					return true
				}
				data = data[n:]
			case syscall.EAGAIN:
				return false
			case syscall.EINTR:
				continue
			default:
				failure = errno
				return true
			}
		}
		return true
	}
	return func(b []byte) error {
		data = b
		failure = nil
		if err := rc.Write(write); err != nil {
			return err
		}
		return failure
	}
}
