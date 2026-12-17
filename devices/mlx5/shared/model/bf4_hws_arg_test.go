//go:build !connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func argRequest(uid uint16, pd uint32, log byte) []byte {
	in := hwsRequest(uid, hwsARG, 0, 36)
	in[12] = log
	binary.BigEndian.PutUint32(in[32:], pd)
	return in
}
func argWQE(sqn, id uint32, index uint16, data byte) []byte {
	w := gtaWQE(sqn, id, index, false, ethernetFrame())
	w[0] = 1
	clear(w[16:])
	for i := 64; i < 128; i++ {
		w[i] = data
	}
	return w
}
func TestHWSARGQueuedWriteAndLifecycle(t *testing.T) {
	m, mem, uid, uar, _, sqn, _ := devxQueueFixture(t)
	pd := get32(m.objects[resourceKey{0x904, sqn}].context[48:], "wq", "pd")
	id := mustCommand(t, m, 0xa00, argRequest(uid, pd, 2))
	leaf := m.hwsLeaves[resourceKey{hwsARG, id}]
	userPostGTA(t, m, mem, uar, sqn, argWQE(sqn, id+3, 0, 0x5a))
	if !bytes.Equal(leaf.argData[192:], bytes.Repeat([]byte{0x5a}, 64)) || !allZero(leaf.argData[:192]) {
		t.Fatal("queued ARG write failed or escaped slot")
	}
	if m.cqs[1].producer != 1 {
		t.Fatal("missing write completion")
	}
	ownerStatus(t, m, 0xa02, hwsRequest(uid, hwsARG, id, 16), 36, 2)
	other := steeringUID(t, m)
	ownerStatus(t, m, 0xa03, hwsRequest(other, hwsARG, id, 16), 16, 3)
	d := steeringRequest(uid, 16)
	binary.BigEndian.PutUint32(d[8:], pd)
	ownerStatus(t, m, 0x801, d, 16, 6)
	userPostGTA(t, m, mem, uar, sqn, argWQE(sqn, id, 2, 0x77))
	if leaf.argData[0] != 0x77 {
		t.Fatal("write did not recover")
	}
	bad := argWQE(sqn, id+3, 4, 0x66)
	bad[16] = 1
	userPostGTA(t, m, mem, uar, sqn, bad)
	if !bytes.Equal(leaf.argData[192:], bytes.Repeat([]byte{0x5a}, 64)) {
		t.Fatal("malformed write changed storage")
	}

	mustCommand(t, m, 0xa03, hwsRequest(uid, hwsARG, id, 16))
	ownerStatus(t, m, 0xa02, hwsRequest(uid, hwsARG, id, 16), 36, 5)
}
func TestHWSARGCapacityAndIsolation(t *testing.T) {
	m, _ := bf4HWSManager(t)
	uid, other := steeringUID(t, m), steeringUID(t, m)
	pd := mustCommand(t, m, 0x800, steeringRequest(uid, 16))
	ownerStatus(t, m, 0xa00, argRequest(other, pd, 0), 16, 3)
	ownerStatus(t, m, 0xa00, argRequest(uid, pd, hwsARGLog+1), 16, 3)
	in := argRequest(uid, pd, hwsARGLog)
	id := mustCommand(t, m, 0xa00, in)
	ownerStatus(t, m, 0xa00, argRequest(uid, pd, 0), 16, 0xf)
	ownerStatus(t, m, 0xa03, hwsRequest(uid, hwsARG, id+1, 16), 16, 3)
	mustCommand(t, m, 0xa03, hwsRequest(uid, hwsARG, id, 16))
	if got := mustCommand(t, m, 0xa00, in); got != id {
		t.Fatal("range reuse")
	}
	m.resetResources()
	if _, ok := m.hwsArguments.Base(id); ok {
		t.Fatal("ARG range reset leak")
	}
	if len(m.hwsLeaves) != 0 {
		t.Fatal("ARG reset leak")
	}
}
func TestHWSARGCompletionFailureAtomic(t *testing.T) {
	m, mem, uid, uar, _, sqn, _ := devxQueueFixture(t)
	pd := get32(m.objects[resourceKey{0x904, sqn}].context[48:], "wq", "pd")
	id := mustCommand(t, m, 0xa00, argRequest(uid, pd, 0))
	leaf := m.hwsLeaves[resourceKey{hwsARG, id}]
	copy(mem.data[0x50000:], argWQE(sqn, id, 0, 0x66))
	binary.BigEndian.PutUint32(mem.data[0x31004:], 2)
	mem.failWrite = 0x4003f
	var db [8]byte
	binary.BigEndian.PutUint32(db[4:], sqn<<8|1)
	if err := m.Write(uint64(uar)<<12|0x800, binary.LittleEndian.Uint64(db[:]), 8); err != nil {
		t.Fatal(err)
	}
	if err := m.HandleEvents(); err == nil {
		t.Fatal("CQ DMA failure hidden")
	}
	if !allZero(leaf.argData) {
		t.Fatal("unpublished ARG write committed")
	}
	mem.failWrite = ^uint64(0)
	resetGTAQueue(t, m, sqn)
	ringOwnedSQ(t, m, uar, sqn)
	if leaf.argData[0] != 0x66 {
		t.Fatal("ARG CQ retry lost write")
	}
}

func TestHWSARGCorePoolWithReservedSlots(t *testing.T) {
	m, mem, uid, uar, _, sqn, _ := devxQueueFixture(t)
	sq := m.objects[resourceKey{0x904, sqn}]
	pd := get32(sq.context[48:], "wq", "pd")
	reserved := mustCommand(t, m, 0xa00, argRequest(uid, pd, 9))
	core := mustCommand(t, m, 0xa00, argRequest(uid, pd, 20))
	leaf := m.hwsLeaves[resourceKey{hwsARG, core}]
	if len(leaf.argData) != 64<<20 {
		t.Fatal("core pool is not backed by 64 MiB")
	}
	last := core + (1 << 20) - 1
	userPostGTA(t, m, mem, uar, sqn, argWQE(sqn, last, 0, 0x5a))
	if !bytes.Equal(leaf.argData[len(leaf.argData)-64:], bytes.Repeat([]byte{0x5a}, 64)) || !allZero(leaf.argData[:len(leaf.argData)-64]) {
		t.Fatal("last-slot write escaped its boundary")
	}
	if !allZero(m.hwsLeaves[resourceKey{hwsARG, reserved}].argData) {
		t.Fatal("core write corrupted reserved pool")
	}
	if _, ok := m.prepareARG(sq, argWQE(sqn, last+1, 2, 0x77)); ok {
		t.Fatal("unallocated slot accepted")
	}
	other := steeringUID(t, m)
	otherPD := mustCommand(t, m, 0x800, steeringRequest(other, 16))
	foreign := mustCommand(t, m, 0xa00, argRequest(other, otherPD, 0))
	if _, ok := m.prepareARG(sq, argWQE(sqn, foreign, 2, 0x77)); ok {
		t.Fatal("foreign owner accepted")
	}
	sameOwnerPD := mustCommand(t, m, 0x800, steeringRequest(uid, 16))
	isolated := mustCommand(t, m, 0xa00, argRequest(uid, sameOwnerPD, 0))
	if _, ok := m.prepareARG(sq, argWQE(sqn, isolated, 2, 0x77)); ok {
		t.Fatal("wrong protection domain accepted")
	}
}
