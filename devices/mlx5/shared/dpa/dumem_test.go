// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestDUMEMBackingAndRevocation(t *testing.T) {
	p, err := NewProcesses(2, 8, 65536, 131072)
	if err != nil {
		t.Fatal(err)
	}
	id, err := p.Create(7)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.BindHeap(7, id, 99, 0x10000, 65536, 12); err != nil {
		t.Fatal(err)
	}
	dumem, base, size, err := p.DUMEM(7, id)
	if err != nil || dumem == 0 || base != 0x10000 || size != 65536 {
		t.Fatal(dumem, base, size, err)
	}
	if _, _, _, err := p.DUMEM(8, id); err != ErrPermission {
		t.Fatal(err)
	}
	if err := p.DUMEMExtent(7, dumem, 0, size); err != nil {
		t.Fatal(err)
	}
	data := []byte{1, 2, 3, 4}
	if err := p.TransferDUMEM(7, dumem, 0, data, true); err == nil {
		t.Fatal("unallocated heap writable")
	}
	create := memoryWire(CreateObject, 7, 0)
	binary.BigEndian.PutUint32(create[32:], 99)
	out := make([]byte, 80)
	if status := p.MemoryCommand(7, create, out); status != 0 {
		t.Fatal(status)
	}
	object := binary.BigEndian.Uint32(out[8:])
	if err := p.TransferDUMEM(7, dumem, 32, data, true); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, 4)
	if err := p.Read(7, id, base+32, got); err != nil || !bytes.Equal(got, data) {
		t.Fatal(got, err)
	}
	if err := p.TransferDUMEM(7, dumem, 32, got, false); err != nil || !bytes.Equal(got, data) {
		t.Fatal(got, err)
	}
	for _, tc := range []struct {
		owner          uint16
		offset, length uint64
	}{{8, 0, 4}, {7, size, 1}, {7, size - 1, 2}, {7, ^uint64(0), 4}, {7, 1, ^uint64(0)}, {7, 0, 0}} {
		if err := p.DUMEMExtent(tc.owner, dumem, tc.offset, tc.length); err == nil {
			t.Fatalf("accepted %+v", tc)
		}
	}
	if err := p.TransferDUMEM(8, dumem, 32, data, true); err != ErrPermission {
		t.Fatal(err)
	}
	if err := p.TransferDUMEM(7, dumem, 4094, data, true); err == nil {
		t.Fatal("crossed unmapped boundary")
	}
	if status := p.MemoryCommand(7, memoryWire(DestroyObject, 7, object), out); status != 0 {
		t.Fatal(status)
	}
	if err := p.TransferDUMEM(7, dumem, 32, got, false); err == nil {
		t.Fatal("freed memory accessible")
	}
	p.Reset()
	if err := p.DUMEMExtent(7, dumem, 0, 4); err != ErrPermission {
		t.Fatal(err)
	}
	next, err := p.Create(7)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.BindHeap(7, next, 99, base, size, 12); err != nil {
		t.Fatal(err)
	}
	newer, _, _, err := p.DUMEM(7, next)
	if err != nil || newer <= dumem {
		t.Fatal(newer, err)
	}
	if err := p.Destroy(7, next); err != nil {
		t.Fatal(err)
	}
	if err := p.DUMEMExtent(7, newer, 0, 4); err != ErrPermission {
		t.Fatal(err)
	}
}

func TestDUMEMExitAndExhaustion(t *testing.T) {
	p := processes(t)
	id, err := p.Create(7)
	if err != nil {
		t.Fatal(err)
	}
	p.nextDUMEM = ^uint32(0)
	if err := p.BindHeap(7, id, 99, 0x10000, 4096, 12); err != ErrLimit || p.entries[id].heap != nil {
		t.Fatal(err)
	}
	p.nextDUMEM = 0
	if err := p.BindHeap(7, id, 99, 0x10000, 4096, 12); err != nil {
		t.Fatal(err)
	}
	dumem, _, _, err := p.DUMEM(7, id)
	if err != nil {
		t.Fatal(err)
	}
	entry := p.entries[id]
	entry.exited = true
	p.entries[id] = entry
	if _, _, _, err := p.DUMEM(7, id); err != ErrClosed {
		t.Fatal(err)
	}
	if err := p.DUMEMExtent(7, dumem, 0, 1); err != ErrClosed {
		t.Fatal(err)
	}
	if err := p.TransferDUMEM(7, dumem, 0, []byte{1}, true); err != ErrClosed {
		t.Fatal(err)
	}
}
