// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"testing"
)

func mailboxDPAImage() []byte {
	b := make([]byte, 256)
	copy(b, []byte{0x7f, 'E', 'L', 'F', 2, 1, 1})
	put16 := func(off int, v uint16) { binary.LittleEndian.PutUint16(b[off:], v) }
	put32 := func(off int, v uint32) { binary.LittleEndian.PutUint32(b[off:], v) }
	put64 := func(off int, v uint64) { binary.LittleEndian.PutUint64(b[off:], v) }
	put16(16, 2)
	put16(18, 243)
	put32(20, 1)
	put64(24, 0x40000000)
	put64(32, 64)
	put64(40, 192)
	put16(52, 64)
	put16(54, 56)
	put16(56, 1)
	put16(58, 64)
	put16(60, 1)
	put32(64, 1)
	put32(68, 5)
	put64(72, 128)
	put64(80, 0x40000000)
	put64(96, 4)
	put64(104, 16)
	put64(112, 1)
	put32(128, 0x00008067) // jalr zero, 0(ra)
	return b
}

func TestDPAProcessMailboxLifecycle(t *testing.T) {
	m, mem, uid, _, _, key, _, _ := counterASOFixture(t)
	raw := mailboxDPAImage()
	if err := mem.Write(0x60000, raw); err != nil {
		t.Fatal(err)
	}
	create := hwsRequest(uid, dpa.ProcessObject, 0, 272)
	binary.BigEndian.PutUint32(create[32:], key)
	binary.BigEndian.PutUint32(create[36:], uint32(len(raw)))
	binary.BigEndian.PutUint64(create[40:], 0x100000000)
	// Unsupported attributes must not consume IDs or create an owner resource.
	create[24] = 0x80
	ownerStatus(t, m, dpa.CreateObject, create, 16, 3)
	if m.dpaProcesses != nil || m.nextDPAProcessID != 0 {
		t.Fatal("failed create published runtime")
	}
	create[24] = 0
	object := mustCommand(t, m, dpa.CreateObject, create)
	if object != 1 {
		t.Fatal(object)
	}
	handle := m.dpaProcessIDs[object]
	got := make([]byte, 4)
	if err := m.dpaProcesses.Fetch(uid, handle, 0x40000000, got); err != nil || binary.LittleEndian.Uint32(got) != 0x8067 {
		t.Fatal(err, got)
	}
	other := steeringUID(t, m)
	ownerStatus(t, m, dpa.DestroyObject, hwsRequest(other, dpa.ProcessObject, object, 16), 16, 5)
	reply := ownerStatus(t, m, dpa.QueryObject, hwsRequest(uid, dpa.ProcessObject, object, 16), 272, 0)
	dumem, heap, _, err := m.dpaProcesses.DUMEM(uid, handle)
	if err != nil || reply[27] != 0 || binary.BigEndian.Uint32(reply[28:]) != dumem || binary.BigEndian.Uint64(reply[56:]) != heap || binary.BigEndian.Uint64(reply[64:]) != 0x40000000 {
		t.Fatal(reply, err)
	}
	ownerStatus(t, m, dpa.QueryObject, hwsRequest(other, dpa.ProcessObject, object, 16), 272, 5)
	allocation := hwsRequest(uid, dpa.MemoryObject, 0, 80)
	binary.BigEndian.PutUint32(allocation[32:], object)
	child := mustCommand(t, m, dpa.CreateObject, allocation)
	ownerStatus(t, m, dpa.DestroyObject, hwsRequest(uid, dpa.ProcessObject, object, 16), 16, 0)
	ownerStatus(t, m, dpa.QueryObject, hwsRequest(uid, dpa.MemoryObject, child, 16), 80, 5)
	if err := m.dpaProcesses.Fetch(uid, handle, 0x40000000, got); err != dpa.ErrPermission {
		t.Fatal(err)
	}
	// Malformed ELF leaves the next public ID available and no live process.
	if err := mem.Write(0x60000, []byte{0}); err != nil {
		t.Fatal(err)
	}
	ownerStatus(t, m, dpa.CreateObject, create, 16, 3)
	if m.dpaProcesses.HasOwner(uid) || m.nextDPAProcessID != 1 {
		t.Fatal("failed image leaked process")
	}
	if err := mem.Write(0x60000, raw); err != nil {
		t.Fatal(err)
	}
	object = mustCommand(t, m, dpa.CreateObject, create)
	if object != 2 {
		t.Fatal(object)
	}
	m.resetResources()
	if len(m.dpaProcessIDs) != 0 || m.nextDPAProcessID != 2 || m.dpaProcesses.HasOwner(uid) {
		t.Fatal("reset failed to revoke process")
	}
}
