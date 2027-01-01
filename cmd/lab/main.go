package main

import (
	"bufio"
	"fmt"
	mochi "github.com/mochi-mqtt/server/v2"
	"github.com/mochi-mqtt/server/v2/hooks/auth"
	"github.com/mochi-mqtt/server/v2/listeners"
	"net"
	"os"
	"time"
)

func main() {
	caps := mochi.NewDefaultServerCapabilities()
	caps.MaximumClientWritesPending = 65536
	server := mochi.New(&mochi.Options{Capabilities: caps})
	server.AddHook(new(auth.AllowHook), nil)
	l := listeners.NewTCP(listeners.Config{ID: "lab", Address: "127.0.0.1:0"})
	if err := server.AddListener(l); err != nil {
		panic(err)
	}
	go server.Serve()
	defer server.Close()
	_, port, _ := net.SplitHostPort(l.Address())
	fmt.Println(port)
	go func() { time.Sleep(3 * time.Minute); os.Exit(0) }()
	bufio.NewReader(os.Stdin).ReadByte()
}
