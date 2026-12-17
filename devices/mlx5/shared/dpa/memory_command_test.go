// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func memoryWire(op uint16, uid uint16, id uint32) []byte {
	size := 16
	if op == CreateObject {
		size = 80
	}
	in := make([]byte, size)
	binary.BigEndian.PutUint16(in, op)
	binary.BigEndian.PutUint16(in[2:], uid)
	binary.BigEndian.PutUint16(in[6:], MemoryObject)
	binary.BigEndian.PutUint32(in[8:], id)
	return in
}
func TestMemoryCommandBackingLifecycle(t *testing.T) {
	p, err := NewProcesses(2, 8, 65536, 131072)
	if err != nil {
		t.Fatal(err)
	}
	id, err := p.Create(7)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.BindHeap(8, id, 99, 0x10000, 65536, 12); err != ErrPermission {
		t.Fatal(err)
	}
	if err := p.BindHeap(7, id, 99, 0x10000, 65536, 12); err != nil {
		t.Fatal(err)
	}
	create := memoryWire(CreateObject, 7, 0)
	binary.BigEndian.PutUint32(create[32:], 99)
	create[39] = 1 // two pages
	out := make([]byte, 80)
	if status := p.MemoryCommand(7, create, out); status != 0 {
		t.Fatal(status)
	}
	object := binary.BigEndian.Uint32(out[8:])
	if object == 0 {
		t.Fatal("missing object")
	}
	query := memoryWire(QueryObject, 7, object)
	if status := p.MemoryCommand(7, query, out); status != 0 {
		t.Fatal(status)
	}
	address := binary.BigEndian.Uint64(out[40:])
	if address != 0x10000 {
		t.Fatal(address)
	}
	data := bytes.Repeat([]byte{0xaa}, 8192)
	if err := p.Write(7, id, address, data); err != nil {
		t.Fatal(err)
	}
	if err := p.Read(7, id, address+8192-1, make([]byte, 2)); err == nil {
		t.Fatal("allocation size wrong")
	}
	foreign := memoryWire(QueryObject, 8, object)
	if status := p.MemoryCommand(8, foreign, out); status != 5 {
		t.Fatal(status)
	}
	if status := p.MemoryCommand(7, memoryWire(DestroyObject, 7, object), out); status != 0 {
		t.Fatal(status)
	}
	if err := p.Read(7, id, address, data); err == nil {
		t.Fatal("destroy left backing")
	}
	if status := p.MemoryCommand(7, query, out); status != 5 {
		t.Fatal(status)
	}
	if status := p.MemoryCommand(7, create, out); status != 0 {
		t.Fatal(status)
	}
	next := binary.BigEndian.Uint32(out[8:])
	if next <= object {
		t.Fatal("stale ID reused")
	}
	if err := p.Read(7, id, address, data); err != nil || !bytes.Equal(data, make([]byte, 8192)) {
		t.Fatal(err)
	}
	if err := p.Destroy(7, id); err != nil {
		t.Fatal(err)
	}
	if len(p.memoryObjects) != 0 {
		t.Fatal("child leak")
	}
	if status := p.MemoryCommand(7, memoryWire(QueryObject, 7, next), out); status != 5 {
		t.Fatal(status)
	}
}
func TestMemoryCommandRejectsUnsupportedAndExhausted(t *testing.T) {
	p := processes(t)
	id, err := p.Create(7)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.BindHeap(7, id, 99, 0x10000, 4096, 12); err != nil {
		t.Fatal(err)
	}
	for _, offset := range []int{28, 39, 48} {
		in := memoryWire(CreateObject, 7, 0)
		binary.BigEndian.PutUint32(in[32:], 99)
		in[offset] = 0x20
		out := bytes.Repeat([]byte{0xaa}, 80)
		if status := p.MemoryCommand(7, in, out); status != 3 || !bytes.Equal(out, bytes.Repeat([]byte{0xaa}, 80)) || p.nextMemoryObject != 0 {
			t.Fatal(status, p.nextMemoryObject)
		}
	}
	in := memoryWire(CreateObject, 7, 0)
	binary.BigEndian.PutUint32(in[32:], 99)
	in[39] = 31
	if status := p.MemoryCommand(7, in, make([]byte, 16)); status != 0xf || p.nextMemoryObject != 0 {
		t.Fatal(status, p.nextMemoryObject)
	}
}
