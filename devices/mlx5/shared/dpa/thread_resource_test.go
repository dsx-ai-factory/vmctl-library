// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"context"
	"encoding/binary"
	"errors"
	"testing"
)

func TestOwnedThreadBackingAndRevocation(t *testing.T) {
	p, _ := NewProcesses(1, 8, 1<<20, 1<<20)
	id, _ := p.Create(7)
	p.BindHeap(7, id, 9, 0x100000, 65536, 12)
	p.Map(7, id, 0x1000, 4, Executable, []byte{0x73, 0, 0, 0})
	p.Map(7, id, 0x2000, 72, Readable|Writable, nil)
	request := ThreadCreate{7, 9, 0x1000, 0, 0x2000, 0, 0}
	if _, err := p.CreateThread(8, id, request, 0x3000, 65536, 4096, 99); err != ErrPermission {
		t.Fatal(err)
	}
	invalid := request
	invalid.Context = 0x3000
	if _, err := p.CreateThread(7, id, invalid, 0x3000, 65536, 4096, 99); err == nil {
		t.Fatal("unmapped context admitted")
	}
	state, err := p.CreateThread(7, id, request, 0x3000, 65536, 4096, 99)
	if err != nil {
		t.Fatal(err)
	}
	var header [40]byte
	if err := p.Read(7, id, state.X[4], header[:]); err != nil || binary.LittleEndian.Uint64(header[8:]) != 99 || binary.LittleEndian.Uint64(header[32:]) != 0x2000 {
		t.Fatal(err, header)
	}
	var stop *ThreadStop
	if err := p.Run(context.Background(), 7, id, state, 10); !errors.As(err, &stop) || state.Retired != 0 {
		t.Fatal("ran before trigger", err)
	}
	if err := p.TriggerThread(7, id, state); err != nil {
		t.Fatal(err)
	}
	if err := p.Run(context.Background(), 7, id, state, 10); !errors.As(err, &stop) || state.Retired != 1 {
		t.Fatal(err)
	}
	copied := *state
	if err := p.DestroyThread(8, id, state); err != ErrPermission {
		t.Fatal(err)
	}
	if err := p.DestroyThread(7, id, state); err != nil {
		t.Fatal(err)
	}
	if err := p.TriggerThread(7, id, &copied); err != ErrClosed {
		t.Fatal(err)
	}
	if err := p.Run(context.Background(), 7, id, &copied, 1); err != ErrClosed {
		t.Fatal(err)
	}
	if err := p.Read(7, id, state.X[4], header[:]); err == nil {
		t.Fatal("stack/header remained mapped")
	}
	next, err := p.CreateThread(7, id, request, 0x3000, 65536, 4096, 100)
	if err != nil || next.X[4] != state.X[4] {
		t.Fatal(err)
	}
	if err := p.Run(context.Background(), 7, id, &copied, 1); err != ErrClosed {
		t.Fatal("allocation reuse revived stale thread", err)
	}
	p.Reset()
	if err := p.TriggerThread(7, id, next); err != ErrPermission {
		t.Fatal(err)
	}
}

func TestThreadStartArgumentTransition(t *testing.T) {
	p, _ := NewProcesses(1, 8, 1<<20, 1<<20)
	id, _ := p.Create(7)
	p.BindHeap(7, id, 9, 0x100000, 65536, 12)
	// addi a0,zero,0; ecall: reschedule after observing the supplied entry state.
	p.Map(7, id, 0x1000, 8, Executable, []byte{0x13, 5, 0, 0, 0x73, 0, 0, 0})
	p.Map(7, id, 0x2000, 72, Readable|Writable, nil)
	state, err := p.CreateThread(7, id, ThreadCreate{7, 9, 0x1000, 123, 0x2000, 0, 0}, 0x3000, 65536, 4096, 0)
	if err != nil {
		t.Fatal(err)
	}
	zero := uint64(0)
	if err := p.StartThread(8, id, state, &zero); err != ErrPermission {
		t.Fatal(err)
	}
	if err := p.StartThread(7, id, state, nil); err != nil || state.X[10] != 123 {
		t.Fatal(err, state.X[10])
	}
	if err := p.StartThread(7, id, state, &zero); err != ErrClosed || state.X[10] != 123 {
		t.Fatal("running update changed argument", err)
	}
	var stop *ThreadStop
	if err := p.Run(context.Background(), 7, id, state, 10); !errors.As(err, &stop) {
		t.Fatal(err)
	}
	if err := p.StartThread(7, id, state, &zero); err != nil || state.X[10] != 0 {
		t.Fatal(err, state.X[10])
	}
	if err := p.Run(context.Background(), 7, id, state, 10); !errors.As(err, &stop) {
		t.Fatal(err)
	}
	if err := p.StartThread(7, id, state, nil); err != nil || state.X[10] != 0 {
		t.Fatal("replacement not retained", err)
	}
}

func TestThreadPinsContextAllocation(t *testing.T) {
	p, _ := NewProcesses(1, 8, 1<<20, 1<<20)
	id, _ := p.Create(7)
	p.BindHeap(7, id, 9, 0x100000, 65536, 12)
	p.Map(7, id, 0x1000, 4, Executable, []byte{0x73, 0, 0, 0})
	create := memoryWire(CreateObject, 7, 0)
	binary.BigEndian.PutUint32(create[32:], 9)
	var out [80]byte
	if s := p.MemoryCommand(7, create, out[:]); s != 0 {
		t.Fatal(s)
	}
	mid := binary.BigEndian.Uint32(out[8:])
	if s := p.MemoryCommand(7, memoryWire(QueryObject, 7, mid), out[:]); s != 0 {
		t.Fatal(s)
	}
	base := binary.BigEndian.Uint64(out[40:])
	// Pin a context inside, rather than at the start of, the allocation.
	state, err := p.CreateThread(7, id, ThreadCreate{7, 9, 0x1000, 0, base + 128, 0, 0}, 0x3000, 65536, 4096, 0)
	if err != nil {
		t.Fatal(err)
	}
	destroy := memoryWire(DestroyObject, 7, mid)
	if s := p.MemoryCommand(7, destroy, out[:]); s != 6 {
		t.Fatal(s)
	}
	if err := p.DestroyThread(7, id, state); err != nil {
		t.Fatal(err)
	}
	if s := p.MemoryCommand(7, destroy, out[:]); s != 0 {
		t.Fatal(s)
	}
	var b [1]byte
	if err := p.Read(7, id, base, b[:]); err == nil {
		t.Fatal("context backing remained")
	}
}

func TestEnableThreadWaitsForCompletion(t *testing.T) {
	for _, early := range []bool{false, true} {
		p, _ := NewProcesses(1, 8, 1<<20, 1<<20)
		id, _ := p.Create(7)
		p.BindHeap(7, id, 9, 0x100000, 65536, 12)
		p.Map(7, id, 0x1000, 4, Executable, []byte{0x73, 0, 0, 0})
		p.Map(7, id, 0x2000, 72, Readable|Writable, nil)
		thread, err := p.CreateThread(7, id, ThreadCreate{7, 9, 0x1000, 123, 0x2000, 0, 0}, 0x3000, 65536, 4096, 0)
		if err != nil {
			t.Fatal(err)
		}
		if early {
			if scheduled, err := p.NotifyThread(7, id, thread); err != nil || scheduled {
				t.Fatal("disabled thread ran", scheduled, err)
			}
		}
		zero := uint64(0)
		if scheduled, err := p.EnableThread(8, id, thread, &zero); err != ErrPermission || scheduled {
			t.Fatal("foreign enable", scheduled, err)
		}
		scheduled, err := p.EnableThread(7, id, thread, &zero)
		if err != nil || scheduled != early {
			t.Fatal("enable scheduling", scheduled, early, err)
		}
		if !early {
			var stop *ThreadStop
			if err := p.Run(context.Background(), 7, id, thread, 4); !errors.As(err, &stop) || thread.Retired != 0 {
				t.Fatal("enabled thread executed without interrupt", err)
			}
			if scheduled, err := p.NotifyThread(7, id, thread); err != nil || !scheduled {
				t.Fatal("lost interrupt", scheduled, err)
			}
		}
		var stop *ThreadStop
		if err := p.Run(context.Background(), 7, id, thread, 4); !errors.As(err, &stop) || thread.Retired != 1 {
			t.Fatal("interrupt failed to execute replaced argument", err, thread.Retired)
		}
	}
}
