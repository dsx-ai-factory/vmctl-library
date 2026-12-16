// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: MIT
package checkpointdata

import (
	"bytes"
	"encoding/json"
	"sync"
	"sync/atomic"
	"testing"
	"unsafe"
)

type encodingHook struct{ Number int }

func (encodingHook) MarshalJSON() ([]byte, error) { panic("encoding hook executed") }

func TestCaptureRejectsExecutionCapabilitiesEvenWhenNil(t *testing.T) {
	for _, data := range []any{
		struct{ Hook func() }{}, struct{ Worker chan int }{}, struct{ Model any }{},
		struct{ Lock sync.Mutex }{}, struct{ Value atomic.Uint64 }{},
		struct{ Address unsafe.Pointer }{}, struct{ Handle uintptr }{},
		struct{ Callbacks []func() }{}, encodingHook{},
	} {
		if _, err := Capture(data); err == nil {
			t.Errorf("accepted runtime capability %T", data)
		}
	}
}

func TestCaptureOwnsAllMutableData(t *testing.T) {
	type child struct{ Payload []byte }
	source := struct {
		Child *child
		Ring  map[string][]uint64
		Raw   json.RawMessage
	}{&child{[]byte("DPA heap")}, map[string][]uint64{"pages": {1, 2}}, json.RawMessage(`{"queue":3}`)}
	data, err := Capture(source)
	if err != nil {
		t.Fatal(err)
	}
	before, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	source.Child.Payload[0] = 'X'
	source.Ring["pages"][0] = 99
	source.Raw[9] = '4'
	after, err := json.Marshal(data)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("capture retained source memory: %s -> %s (%v)", before, after, err)
	}
}

func TestCaptureRejectsCycles(t *testing.T) {
	type node struct{ Next *node }
	n := &node{}
	n.Next = n
	if _, err := Capture(n); err == nil {
		t.Fatal("accepted cyclic data instead of graph IDs")
	}
}
