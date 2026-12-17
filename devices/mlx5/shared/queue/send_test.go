// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package queue

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dma"
	"testing"
)

type sendMemory []byte

func (m sendMemory) Read(a uint64, d []byte) error {
	if a > uint64(len(m)) || uint64(len(d)) > uint64(len(m))-a {
		return fault
	}
	copy(d, m[a:])
	return nil
}
func (m sendMemory) Write(a uint64, d []byte) error {
	if a > uint64(len(m)) || uint64(len(d)) > uint64(len(m))-a {
		return fault
	}
	copy(m[a:], d)
	return nil
}
func sendFixture() (*SendQueue, sendMemory) {
	m := make(sendMemory, 8192)
	w := m[4096:]
	binary.BigEndian.PutUint32(w, 0xa)
	binary.BigEndian.PutUint32(w[4:], 7<<8|2)
	w[11] = 8
	binary.BigEndian.PutUint32(w[16:], 5)
	binary.BigEndian.PutUint32(w[20:], 0x123)
	binary.BigEndian.PutUint64(w[24:], 128)
	copy(m[128:], "hello")
	q := &SendQueue{QPN: 7, PD: 9, Ring: dma.Ring{Pages: []uint64{4096}, PageShift: 12, LogSize: 2, LogStride: 6}}
	q.ReadKey = func(memory dma.Memory, key, pd uint32, address uint64, dst []byte) error {
		if key != 0x123 || pd != 9 {
			return fault
		}
		return memory.Read(address, dst)
	}
	q.Deliver = func([]byte) error { return nil }
	q.Complete = func(uint16, byte) error { return nil }
	return q, m
}
func TestSendDeliveryAndCompletionRetry(t *testing.T) {
	q, m := sendFixture()
	delivered, completed := 0, 0
	blocked := true
	q.Deliver = func(payload []byte) error {
		if !bytes.Equal(payload, []byte("hello")) {
			t.Fatal(payload)
		}
		delivered++
		return nil
	}
	q.Complete = func(counter uint16, opcode byte) error {
		if counter != 0 || opcode != 0xa {
			t.Fatal(counter, opcode)
		}
		if blocked {
			return fault
		}
		completed++
		return nil
	}
	if err := q.Submit(m, 7, 1); !errors.Is(err, fault) || delivered != 1 || q.Consumer() != 0 {
		t.Fatal(err, delivered, q.Consumer())
	}
	// Work already delivered must not be fetched or delivered a second time.
	copy(m[128:], "other")
	blocked = false
	if err := q.Submit(m, 7, 1); err != nil || delivered != 1 || completed != 1 || q.Consumer() != 1 {
		t.Fatal(err, delivered, completed, q.Consumer())
	}
	if err := q.Submit(m, 7, 1); err != nil || completed != 1 {
		t.Fatal(err, completed)
	}
}
func TestSendRejectsBeforeDelivery(t *testing.T) {
	for _, mutate := range []func(*SendQueue, sendMemory){
		func(q *SendQueue, m sendMemory) { q.QPN = 8 },
		func(q *SendQueue, m sendMemory) { m[4099] = 8 },
		func(q *SendQueue, m sendMemory) { m[4103] = 1 },
		func(q *SendQueue, m sendMemory) { m[4098] = 1 },
		func(q *SendQueue, m sendMemory) { m[4112] = 0x80 },
		func(q *SendQueue, m sendMemory) { m[4119] = 0 },
		func(q *SendQueue, m sendMemory) { m[4107] = 0x10 },
	} {
		q, m := sendFixture()
		mutate(q, m)
		deliveries := 0
		q.Deliver = func([]byte) error { deliveries++; return nil }
		if err := q.Submit(m, 7, 1); err == nil || deliveries != 0 || q.Consumer() != 0 {
			t.Fatal(err, deliveries, q.Consumer())
		}
	}
}
func TestSendReceiveBackpressureAndWrap(t *testing.T) {
	q, m := sendFixture()
	q.consumer = 65535
	copy(m[4096+192:], m[4096:4096+32])
	binary.BigEndian.PutUint16(m[4096+193:], 65535)
	attempts := 0
	q.Deliver = func([]byte) error {
		attempts++
		if attempts == 1 {
			return fault
		}
		return nil
	}
	q.Complete = func(counter uint16, _ byte) error {
		if counter != 65535 {
			t.Fatal(counter)
		}
		return nil
	}
	if err := q.Submit(m, 7, 0); err != fault || q.Consumer() != 65535 {
		t.Fatal(err, q.Consumer())
	}
	if err := q.Submit(m, 7, 0); err != nil || q.Consumer() != 65536 || attempts != 2 {
		t.Fatal(err, q.Consumer(), attempts)
	}
}

func TestPublicPCCStartupFirstErrorCompletionMode(t *testing.T) {
	// Captured public installed PCC startup SEND: CE=1, 3072 bytes, owned key.
	w, err := hex.DecodeString("0000000a40000402000000040000000000000c0000000700000000010000b0000000000000000000000000000000000000000000000000000000000000000000")
	if err != nil {
		t.Fatal(err)
	}
	q, m := sendFixture()
	q.QPN = 0x400004
	copy(m[4096:], w)
	copy(m[4160:], w)
	binary.BigEndian.PutUint16(m[4161:], 1)
	m[4171] = 8 // A subsequent signaled SEND covers the preceding successful work.
	q.ReadKey = func(_ dma.Memory, key, pd uint32, address uint64, dst []byte) error {
		if key != 0x700 || pd != 9 || address != 0x10000b000 || len(dst) != 3072 {
			t.Fatal(key, pd, address, len(dst))
		}
		for i := range dst {
			dst[i] = byte(i)
		}
		return nil
	}
	delivered, completed := 0, 0
	q.Deliver = func(p []byte) error {
		for i, v := range p {
			if v != byte(i) {
				t.Fatal("payload changed")
			}
		}
		delivered++
		return nil
	}
	q.Complete = func(counter uint16, op byte) error {
		if counter != 1 || op != 0xa {
			t.Fatal("unexpected success completion", counter, op)
		}
		completed++
		return nil
	}
	if err := q.Submit(m, q.QPN, 2); err != nil || delivered != 2 || completed != 1 || q.Consumer() != 2 {
		t.Fatal(err, delivered, completed, q.Consumer())
	}
}
