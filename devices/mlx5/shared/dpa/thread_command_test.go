// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"context"
	"encoding/binary"
	"errors"
	"testing"
)

func TestDecodePublicThreadCreate(t *testing.T) {
	// Offsets verified by executing public flexio_prm_thread_create26.01.3154.
	wire := make([]byte, 144)
	binary.BigEndian.PutUint16(wire, CreateObject)
	binary.BigEndian.PutUint16(wire[2:], 7)
	binary.BigEndian.PutUint16(wire[6:], ThreadObject)
	binary.BigEndian.PutUint32(wire[32:], 123)
	binary.BigEndian.PutUint64(wire[40:], 0x40011d4a)
	binary.BigEndian.PutUint64(wire[48:], 0x100001234)
	binary.BigEndian.PutUint64(wire[72:], 0x100004000)
	r, s := DecodeThreadCreate(wire, 16)
	if s != 0 || r != (ThreadCreate{7, 123, 0x40011d4a, 0x100001234, 0x100004000, 0, 0}) {
		t.Fatal(r, s)
	}
	for _, off := range []int{4, 8, 12, 16, 24, 36, 56, 68, 80, 84, 88, 92, 143} {
		bad := append([]byte(nil), wire...)
		bad[off] = 1
		if _, s := DecodeThreadCreate(bad, 16); s != 3 {
			t.Fatal(off, s)
		}
	}
	for _, n := range []int{0, 16, 143} {
		if _, s := DecodeThreadCreate(wire[:n], 16); s != 0x50 {
			t.Fatal(n, s)
		}
	}
	if _, s := DecodeThreadCreate(wire, 15); s != 0x51 {
		t.Fatal(s)
	}
	for _, addr := range []uint64{0, 1, ^uint64(0) - 7} {
		binary.BigEndian.PutUint64(wire[72:], addr)
		if _, s := DecodeThreadCreate(wire, 16); s != 3 {
			t.Fatal(addr, s)
		}
	}
}

func TestDecodeThreadStart(t *testing.T) {
	wire := make([]byte, 144)
	binary.BigEndian.PutUint16(wire, 0xa01)
	binary.BigEndian.PutUint16(wire[2:], 7)
	binary.BigEndian.PutUint16(wire[6:], ThreadObject)
	binary.BigEndian.PutUint32(wire[8:], 123)
	binary.BigEndian.PutUint64(wire[16:], 1)
	binary.BigEndian.PutUint32(wire[56:], 0x100)
	got, status := DecodeThreadStart(wire, 16)
	if status != 0 || got != (ThreadStart{Owner: 7, ID: 123}) {
		t.Fatal(got, status)
	}
	binary.BigEndian.PutUint64(wire[48:], 0x1122334455667788)
	if _, status := DecodeThreadStart(wire, 16); status != 3 {
		t.Fatal("argument without mask", status)
	}
	binary.BigEndian.PutUint64(wire[16:], 3)
	got, status = DecodeThreadStart(wire, 16)
	if status != 0 || !got.ReplaceArgument || got.Argument != 0x1122334455667788 {
		t.Fatal(got, status)
	}
	for _, offset := range []int{4, 12, 24, 32, 40, 60, 143} {
		bad := append([]byte(nil), wire...)
		bad[offset] = 1
		if _, s := DecodeThreadStart(bad, 16); s != 3 {
			t.Fatal(offset, s)
		}
	}
	wire[58] = 2
	if _, s := DecodeThreadStart(wire, 16); s != 2 {
		t.Fatal(s)
	}
}

func TestStrictThreadAffinity(t *testing.T) {
	wire := make([]byte, 144)
	binary.BigEndian.PutUint16(wire, CreateObject)
	binary.BigEndian.PutUint16(wire[2:], 7)
	binary.BigEndian.PutUint16(wire[6:], ThreadObject)
	binary.BigEndian.PutUint32(wire[32:], 9)
	binary.BigEndian.PutUint64(wire[40:], 0x1000)
	binary.BigEndian.PutUint64(wire[72:], 0x2000)
	// Public flexio_prm_thread_create: affinity type1, EU23.
	wire[57] = 1
	binary.BigEndian.PutUint16(wire[70:], 23)
	request, status := DecodeThreadCreate(wire, 16)
	if status != 0 || request.AffinityType != 1 || request.AffinityID != 23 {
		t.Fatal(request, status)
	}
	for _, tc := range []struct {
		kind byte
		id   uint16
	}{{0, 23}, {2, 23}, {1, 256}, {9, 23}} {
		wire[57] = tc.kind
		binary.BigEndian.PutUint16(wire[70:], tc.id)
		if _, status := DecodeThreadCreate(wire, 16); status == 0 {
			t.Fatal("invalid affinity accepted", tc)
		}
	}
	p, _ := NewProcesses(1, 8, 1<<20, 1<<20)
	id, _ := p.Create(7)
	p.BindHeap(7, id, 9, 0x100000, 65536, 12)
	p.Map(7, id, 0x1000, 4, Executable, []byte{0x73, 0, 0, 0})
	p.Map(7, id, 0x2000, 72, Readable|Writable, nil)
	thread, err := p.CreateThread(7, id, request, 0x3000, 65536, 4096, 0)
	if err != nil {
		t.Fatal(err)
	}
	for n := 0; n < 2; n++ {
		if err := p.TriggerThread(7, id, thread); err != nil {
			t.Fatal(err)
		}
		var stop *ThreadStop
		if err := p.Run(context.Background(), 7, id, thread, 1); !errors.As(err, &stop) {
			t.Fatal(err)
		}
		out := make([]byte, 144)
		if err := p.QueryThread(7, id, thread, 1, out); err != nil || out[57] != 1 || binary.BigEndian.Uint16(out[70:]) != 23 {
			t.Fatal("binding changed", err, out)
		}
	}
	if err := p.DestroyThread(7, id, thread); err != nil {
		t.Fatal(err)
	}
	if err := p.TriggerThread(7, id, thread); err != ErrClosed {
		t.Fatal("destroyed binding revived", err)
	}
}
