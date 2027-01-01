package main

import (
	"bytes"
	"testing"
)

func TestReusedTopicHeader(t *testing.T) {
	topic := field(nil, "USEPI/SIM/test/temperature")
	b := append(make([]byte, 5), topic...)
	for _, n := range []int{1, 99, 126, 127, 128, 256, 16383, 16384, 300, 5} {
		payload := bytes.Repeat([]byte{48}, n)
		var offset int
		b, offset = fillPacket(b, len(topic), payload)
		ref := append(append(fixed(nil, 48, len(topic)+n), topic...), payload...)
		if !bytes.Equal(b[offset:], ref) {
			t.Fatal("wrong header or topic after resize", n)
		}
	}
}
