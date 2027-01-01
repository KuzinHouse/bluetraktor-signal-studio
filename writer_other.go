//go:build !linux

package main

import "net"

func dedicatedWriter(c net.Conn) func([]byte) error { return normalWrite(c) }
