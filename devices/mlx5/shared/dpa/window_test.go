// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"bytes"
	"context"
	"encoding/binary"
	"testing"
)

// Test endpoint implements live key/range validation and actual backing memory.
type testHostWindow struct {
	space *Space
	key   uint32
}

func (w *testHostWindow) Read(key uint32, a uint64, b []byte) error {
	if key != w.key {
		return ErrPermission
	}
	return w.space.Read(a, b)
}
func (w *testHostWindow) Write(key uint32, a uint64, b []byte) error {
	if key != w.key {
		return ErrPermission
	}
	return w.space.Write(a, b)
}
func TestHostWindowMapping(t *testing.T) {
	p, _ := NewProcesses(1, 4, 4096, 4096)
	id, _ := p.Create(1)
	p.Map(1, id, 0x1000, 4, Executable, []byte{0x73, 0, 0, 0})
	host, _ := NewSpace(4096, 2)
	host.Map(0x3000, 4096, Readable|Writable, nil)
	backend := &testHostWindow{host, 17}
	if err := p.BindWindow(2, id, 5, backend); err != ErrPermission {
		t.Fatal(err)
	}
	if err := p.BindWindow(1, id, 5, backend); err != nil {
		t.Fatal(err)
	}
	for slot := 0; slot < 2; slot++ {
		state := Thread{PC: 0x1000}
		state.X[10] = 5
		state.X[17] = 3 + uint64(slot)*4
		if err := p.Run(context.Background(), 1, id, &state, 1); err != nil || state.X[10] != 1 {
			t.Fatal(err)
		}
		memory := processMemory{p.entries[id].memory, p, id, &state}
		addr := uint64(8+slot)<<60 | 0x3000
		if err := memory.Write(addr, []byte{1}); err != ErrPermission {
			t.Fatal(err)
		}
		var key [4]byte
		binary.LittleEndian.PutUint32(key[:], 17)
		if err := memory.Write(windowConfigBase+uint64(slot)*64, key[:]); err != nil {
			t.Fatal(err)
		}
		if err := memory.Write(addr, []byte{1, 2, 3}); err != nil {
			t.Fatal(err)
		}
		got := make([]byte, 3)
		if err := host.Read(0x3000, got); err != nil || !bytes.Equal(got, []byte{1, 2, 3}) {
			t.Fatal(err, got)
		}
		if err := memory.Read(addr, got); err != nil {
			t.Fatal(err)
		}
		if err := memory.Fetch(addr, got); err != ErrPermission {
			t.Fatal(err)
		}
		if _, err := memory.swap(addr, 4, 0); err != ErrPermission {
			t.Fatal(err)
		}
		if err := memory.Write(uint64(8+slot)<<60|((1<<60)-1), []byte{1, 2}); err != ErrRange {
			t.Fatal(err)
		}
		backend.key = 18
		if err := memory.Write(addr, []byte{9}); err != ErrPermission {
			t.Fatal(err)
		}
		backend.key = 17
		if err := p.UnbindWindow(1, id, 5); err != nil {
			t.Fatal(err)
		}
		if err := p.BindWindow(1, id, 5, backend); err != nil {
			t.Fatal(err)
		}
		if err := memory.Write(addr, []byte{9}); err != ErrPermission {
			t.Fatal("stale binding revived", err)
		}
	}
}

func TestDefaultWindowInheritance(t *testing.T) {
	p, _ := NewProcesses(1, 4, 4096, 4096)
	id, _ := p.Create(1)
	if err := p.Map(1, id, 0x1000, 4, Executable, []byte{0x13, 0, 0, 0}); err != nil {
		t.Fatal(err)
	}
	host, _ := NewSpace(4096, 1)
	host.Map(0, 4096, Readable|Writable, nil)
	if err := p.BindWindow(1, id, 7, &testHostWindow{host, 9}); err != nil {
		t.Fatal(err)
	}
	if err := p.SetDefaultWindow(2, id, 7); err != ErrPermission {
		t.Fatal(err)
	}
	if err := p.SetDefaultWindow(1, id, 7); err != nil {
		t.Fatal(err)
	}
	state := Thread{PC: 0x1000}
	if err := p.Run(context.Background(), 1, id, &state, 1); err != nil {
		t.Fatal(err)
	}
	memory := processMemory{p.entries[id].memory, p, id, &state}
	if err := memory.Write(windowConfigBase, []byte{9, 0, 0, 0}); err != nil {
		t.Fatal(err)
	}
	if err := memory.Write(1<<63, []byte{42}); err != nil {
		t.Fatal(err)
	}
	var got [1]byte
	host.Read(0, got[:])
	if got[0] != 42 {
		t.Fatal(got)
	}
	p.UnbindWindow(1, id, 7)
	p.BindWindow(1, id, 7, &testHostWindow{host, 9})
	fresh := Thread{PC: 0x1000}
	p.Run(context.Background(), 1, id, &fresh, 1)
	if err := (processMemory{p.entries[id].memory, p, id, &fresh}).Write(windowConfigBase, []byte{9, 0, 0, 0}); err != ErrPermission {
		t.Fatal("revoked default revived", err)
	}
}
