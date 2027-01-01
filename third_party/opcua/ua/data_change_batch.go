package ua

import (
	"bytes"
	"sync"
)

var changeBuffers = sync.Pool{New: func() any { return new(bytes.Buffer) }}

// Buffer frequent scalar notifications to avoid a partition write per field.
// Use the standard DataValue encoder for all types and timestamp combinations.
func (enc *BinaryEncoder) writeChanges(d DataChangeNotification) error {
	b := changeBuffers.Get().(*bytes.Buffer)
	b.Reset()
	defer func() {
		if b.Cap() <= 512*1024 {
			changeBuffers.Put(b)
		}
	}()
	e := NewBinaryEncoder(b, enc.ec)
	if err := e.WriteInt32(int32(len(d.MonitoredItems))); err != nil {
		return err
	}
	for i := range d.MonitoredItems {
		m := &d.MonitoredItems[i]
		if err := e.WriteUInt32(m.ClientHandle); err != nil {
			return err
		}
		if err := e.WriteDataValue(m.Value); err != nil {
			return err
		}
	}
	if err := e.WriteInt32(0); err != nil {
		return err
	}
	if n, err := enc.w.Write(b.Bytes()); err != nil || n != b.Len() {
		return BadEncodingError
	}
	return nil
}
