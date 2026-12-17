// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"bytes"
	"testing"
)

func TestPageAllocationBoundsAndReuse(t *testing.T) {
	p, err := NewProcesses(1, 8, 65536, 65536)
	if err != nil {
		t.Fatal(err)
	}
	id, err := p.Create(7)
	if err != nil {
		t.Fatal(err)
	}
	// Deliberately insert higher address first to exercise unordered mappings.
	for _, a := range []uint64{0x5000, 0x2000} {
		if err := p.Map(7, id, a, 4096, Readable|Executable, nil); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := p.AllocatePages(8, id, 0x1001, 0x8fff, 12, 1); err != ErrPermission {
		t.Fatal(err)
	}
	a, err := p.AllocatePages(7, id, 0x1001, 0x8fff, 12, 1)
	if err != nil || a != 0x3000 {
		t.Fatal(a, err)
	}
	data := bytes.Repeat([]byte{0xaa}, 8192)
	if err := p.Write(7, id, a, data); err != nil {
		t.Fatal(err)
	}
	if err := p.Read(7, id, a+8192-1, make([]byte, 2)); err == nil {
		t.Fatal("allocation spills into executable mapping")
	}
	if err := p.Unmap(7, id, a); err != nil {
		t.Fatal(err)
	}
	b, err := p.AllocatePages(7, id, 0x1001, 0x8fff, 12, 1)
	if err != nil || b != a {
		t.Fatal(b, err)
	}
	if err := p.Read(7, id, b, data); err != nil || !bytes.Equal(data, make([]byte, 8192)) {
		t.Fatal("reuse was not zeroed", err)
	}
	for _, args := range [][2]uint{{63, 1}, {12, 63}, {5, 0}} {
		if _, err := p.AllocatePages(7, id, 0x1000, 0x9000, args[0], args[1]); err != ErrRange {
			t.Fatal(err)
		}
	}
	if _, err := p.AllocatePages(7, id, ^uint64(0)-1024, 4096, 12, 0); err != ErrRange {
		t.Fatal(err)
	}
	if _, err := p.AllocatePages(7, id, 0x2000, 4096, 12, 0); err != ErrLimit {
		t.Fatal(err)
	}
	p.Reset()
	if _, err := p.AllocatePages(7, id, 0x1000, 4096, 12, 0); err != ErrPermission {
		t.Fatal(err)
	}
}
