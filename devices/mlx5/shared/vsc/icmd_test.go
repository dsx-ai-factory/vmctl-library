// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package vsc

import (
	"encoding/binary"
	"testing"
	"time"
)

func transfer(t *testing.T, g *Gateway, space, address uint32, value *uint32) uint32 {
	t.Helper()
	g.Write(4, uint64(space), 4)
	g.Write(12, g.Read(8, 4), 4)
	request := address
	if value != nil {
		g.Write(20, uint64(*value), 4)
		request |= 1 << 31
	}
	g.Write(16, uint64(request), 4)
	status := uint32(g.Read(16, 4))
	result := uint32(g.Read(20, 4))
	g.Write(12, 0, 4)
	if status&(1<<30) != 0 {
		t.Fatalf("gateway rejected space/address %x/%x: %x", space, address, status)
	}
	return result
}
func put(t *testing.T, g *Gateway, space, address, value uint32) {
	t.Helper()
	transfer(t, g, space, address, &value)
}
func TestICMDRegisterTransportAndIsolation(t *testing.T) {
	g := New(0x224)
	calls := 0
	handler := func(id uint16, write bool, payload []byte) byte {
		calls++
		if id != 0x7004 || write || len(payload) != 16 {
			t.Fatal("wrong decoded request")
		}
		payload[0] = 0x80
		return 0
	}
	g.AccessRegister = handler
	for _, space := range []uint64{1, 2, 3, 10} {
		g.Write(4, space, 4)
		if g.Read(4, 4)&(1<<29) == 0 {
			t.Fatalf("missing implemented space %d", space)
		}
	}
	for _, space := range []uint64{4, 6, 7, 8, 0x102} {
		g.Write(4, space, 4)
		if g.Read(4, 4)&(1<<29) != 0 {
			t.Fatalf("unsupported space %d advertised", space)
		}
	}
	put(t, g, 10, 0, 0x1234)
	put(t, g, 10, 0, 0x5678)
	if got := transfer(t, g, 10, 0, nil); got != 0x1234 {
		t.Fatal("contender stole semaphore")
	}
	if got := transfer(t, g, 1, 0x1000, nil); got != 1024 {
		t.Fatal("wrong mailbox bound")
	}
	mailbox := make([]byte, 36)
	binary.BigEndian.PutUint16(mailbox, 0x0804)
	binary.BigEndian.PutUint16(mailbox[4:], 0x7004)
	mailbox[6], mailbox[7] = 1, 1
	binary.BigEndian.PutUint16(mailbox[16:], 0x1805)
	for off := 0; off < len(mailbox); off += 4 {
		put(t, g, 1, 0x100000+uint32(off), binary.BigEndian.Uint32(mailbox[off:]))
	}
	put(t, g, 1, 0, 0x90010001)
	if got := transfer(t, g, 1, 0, nil); got != 0x90010000 || calls != 1 {
		t.Fatalf("completion/calls %x/%d", got, calls)
	}
	if got := transfer(t, g, 1, 0x100004, nil); got != 0x70048101 {
		t.Fatalf("missing register response bit: %x", got)
	}
	if got := transfer(t, g, 1, 0x100014, nil); got != 0x80000000 {
		t.Fatalf("missing real callback payload %x", got)
	}
	put(t, g, 1, 0, 0x12340001)
	if got := transfer(t, g, 1, 0, nil); got != 0x12340700 || calls != 1 {
		t.Fatal("unsupported command accepted")
	}
	put(t, g, 1, 0x100000, 0)
	put(t, g, 1, 0, 0x90010001)
	if got := transfer(t, g, 1, 0, nil); got != 0x90010300 || calls != 1 {
		t.Fatal("malformed register command accepted")
	}
	g.icmdActivity = time.Now().Add(-11 * time.Second)
	if got := transfer(t, g, 10, 0, nil); got != 0 {
		t.Fatal("abandoned semaphore retained")
	}
	if got := transfer(t, g, 1, 0x100014, nil); got != 0 {
		t.Fatal("abandoned mailbox retained")
	}
	g.Reset()
	if g.AccessRegister == nil || transfer(t, g, 2, 0xf0014, nil) != 0x224 {
		t.Fatal("reset lost board authority")
	}
}

func TestRegisterRequestRejectsMalformedTLVs(t *testing.T) {
	valid := make([]byte, 36)
	binary.BigEndian.PutUint16(valid, 0x0804)
	valid[6], valid[7] = 1, 1
	binary.BigEndian.PutUint16(valid[16:], 0x1805)
	for _, mutate := range []func([]byte){func(b []byte) { b[2] = 1 }, func(b []byte) { b[3] = 1 }, func(b []byte) { b[6] = 3 }, func(b []byte) { b[7] = 0 }, func(b []byte) { b[16] = 0 }, func(b []byte) { b[18] = 1 }, func(b []byte) { binary.BigEndian.PutUint16(b[16:], 0x1fff) }} {
		b := append([]byte(nil), valid...)
		mutate(b)
		if _, _, _, ok := RegisterRequest(b); ok {
			t.Fatalf("accepted malformed TLV %x", b)
		}
	}
	for n := 0; n < len(valid); n++ {
		if _, _, _, ok := RegisterRequest(valid[:n]); ok {
			t.Fatalf("accepted truncated payload %d", n)
		}
	}
}

func TestFlashSemaphoreIsIndependentBoundedAndResettable(t *testing.T) {
	g := New(0x224)
	g.AccessRegister = func(uint16, bool, []byte) byte { return 6 }
	put(t, g, 10, 0, 0x11)
	put(t, g, 10, 0x10, 0x22)
	put(t, g, 10, 0x10, 0x33)
	if transfer(t, g, 10, 0x10, nil) != 0x22 || transfer(t, g, 10, 0, nil) != 0x11 {
		t.Fatal("semaphore ownership lost")
	}
	put(t, g, 10, 0, 0)
	if transfer(t, g, 10, 0x10, nil) != 0x22 {
		t.Fatal("ICMD release unlocked flash")
	}
	g.flashActivity = time.Now().Add(-11 * time.Second)
	if transfer(t, g, 10, 0x10, nil) != 0 {
		t.Fatal("abandoned flash owner retained")
	}
	put(t, g, 10, 0x10, 0x44)
	g.Reset()
	if transfer(t, g, 10, 0x10, nil) != 0 {
		t.Fatal("reset retained flash owner")
	}
}

func TestICMDDeferredRegisterPreservesRequestAndBusy(t *testing.T) {
	g := New(0x224)
	ready := false
	calls := 0
	g.AccessRegister = func(id uint16, write bool, p []byte) byte {
		calls++
		if id != 0x506e || write || p[0] != 9 {
			t.Fatal("pending request changed")
		}
		p[0] = 42
		if !ready {
			return RegisterPending
		}
		return 0
	}
	put(t, g, 10, 0, 11)
	mailbox := make([]byte, 36)
	binary.BigEndian.PutUint16(mailbox, 0x0804)
	binary.BigEndian.PutUint16(mailbox[4:], 0x506e)
	mailbox[6], mailbox[7], mailbox[20] = 1, 1, 9
	binary.BigEndian.PutUint16(mailbox[16:], 0x1805)
	for off := 0; off < len(mailbox); off += 4 {
		put(t, g, 1, 0x100000+uint32(off), binary.BigEndian.Uint32(mailbox[off:]))
	}
	put(t, g, 1, 0, 0x90010001)
	for range 3 {
		if transfer(t, g, 1, 0, nil) != 0x90010001 || g.mailbox[20] != 9 || g.mailbox[6] != 1 {
			t.Fatal("premature completion")
		}
	}
	if g.writeSpace(0x100014, 0) || g.writeSpace(0, 0x90010001) {
		t.Fatal("overwrote pending mailbox")
	}
	ready = true
	if transfer(t, g, 1, 0, nil) != 0x90010000 || g.mailbox[20] != 42 || g.mailbox[6] != 0x81 {
		t.Fatal("lost reply")
	}
	oldCalls := calls
	transfer(t, g, 1, 0, nil)
	if calls != oldCalls {
		t.Fatal("completed command executed twice")
	}
	g.Reset()
	if g.command != 0 || g.icmdSemaphore != 0 {
		t.Fatal("reset retained pending state")
	}
}
