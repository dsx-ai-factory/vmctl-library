// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"context"
	"encoding/binary"
	"testing"
)

func TestOwnedTimeCSR(t *testing.T) {
	p, _ := NewProcesses(1, 4, 4096, 4096)
	id, _ := p.Create(7)
	code := make([]byte, 4)
	binary.LittleEndian.PutUint32(code, 0xc0102573)
	if err := p.Map(7, id, 0x1000, 4, Executable, code); err != nil {
		t.Fatal(err)
	}
	state := Thread{PC: 0x1000}
	if err := p.Run(context.Background(), 7, id, &state, 1); err == nil {
		t.Fatal("unbound clock accepted")
	}
	now := uint64(0x123456789)
	if err := p.BindTimeSource(8, id, func() uint64 { return now }); err != ErrPermission {
		t.Fatal(err)
	}
	if err := p.BindTimeSource(7, id, func() uint64 { return now }); err != nil {
		t.Fatal(err)
	}
	if err := p.BindTimeSource(7, id, func() uint64 { return 0 }); err != ErrBusy {
		t.Fatal(err)
	}
	for _, advance := range []uint64{0, 100, 0, 5000000} {
		now += advance
		state = Thread{PC: 0x1000}
		if err := p.Run(context.Background(), 7, id, &state, 1); err != nil || state.X[10] != now {
			t.Fatal(err, state.X[10], now)
		}
	}
	for _, ins := range []uint32{0xc0101573, 0xc010a573, 0xc0202573} {
		p.Unmap(7, id, 0x1000)
		binary.LittleEndian.PutUint32(code, ins)
		p.Map(7, id, 0x1000, 4, Executable, code)
		state = Thread{PC: 0x1000}
		if err := p.Run(context.Background(), 7, id, &state, 1); err == nil {
			t.Fatalf("unsupported CSR %#x", ins)
		}
	}
}
