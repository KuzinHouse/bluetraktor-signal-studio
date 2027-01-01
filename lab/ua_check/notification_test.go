package main

import (
	"github.com/gopcua/opcua/ua"
	"reflect"
	"testing"
	"time"
)

func TestClientDecode(t *testing.T) {
	type stock ua.DataChangeNotification
	d := ua.DataChangeNotification{}
	now := time.Unix(1780000000, 123456700).UTC()
	for i := 0; i < 2117; i++ {
		val := []any{true, float64(i), "сигнал"}[i%3]
		v := &ua.DataValue{Value: ua.MustVariant(val), SourceTimestamp: now, ServerTimestamp: now.Add(time.Millisecond)}
		v.UpdateMask()
		d.MonitoredItems = append(d.MonitoredItems, &ua.MonitoredItemNotification{ClientHandle: uint32(i), Value: v})
	}
	packet, e := ua.Encode(&d)
	if e != nil {
		t.Fatal(e)
	}
	var got ua.DataChangeNotification
	var want stock
	n, e := ua.Decode(packet, &got)
	if e != nil || n != len(packet) {
		t.Fatal(n, e)
	}
	n, e = ua.Decode(packet, &want)
	if e != nil || n != len(packet) {
		t.Fatal(n, e)
	}
	if !reflect.DeepEqual(got, ua.DataChangeNotification(want)) {
		t.Fatal("notification mismatch")
	}
	var truncated ua.DataChangeNotification
	if _, e = ua.Decode(packet[:len(packet)-1], &truncated); e == nil {
		t.Fatal("accepted incomplete notification")
	}
}
