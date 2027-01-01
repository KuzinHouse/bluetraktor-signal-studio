package ua

import (
	"bytes"
	"testing"
	"time"
)

func TestBatch(t *testing.T) {
	type generic DataChangeNotification
	now := time.Now()
	d := DataChangeNotification{}
	for i := 0; i < 800; i++ {
		for _, v := range []any{true, float64(i), "hello"} {
			d.MonitoredItems = append(d.MonitoredItems, MonitoredItemNotification{uint32(i), NewDataValue(v, Good, now, 0, now, 0)})
		}
	}
	var a, b bytes.Buffer
	if err := NewBinaryEncoder(&a, nil).Encode(generic(d)); err != nil {
		t.Fatal(err)
	}
	if err := NewBinaryEncoder(&b, nil).Encode(d); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a.Bytes(), b.Bytes()) {
		t.Fatalf("different outputs %d vs %d, tails %x vs %x", a.Len(), b.Len(), a.Bytes()[a.Len()-4:], b.Bytes()[b.Len()-4:])
	}
}
