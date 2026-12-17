// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package vsc

import "testing"

func TestDiscoveryAndAccessBoundaries(t *testing.T) {
	g := New(0x224)
	g.Write(4, 2, 2)
	if g.Read(4, 4) != 2|1<<29 {
		t.Fatal("CR space not discoverable")
	}
	g.Write(16, 0xf0014, 4)
	if g.Read(16, 4)&(1<<30) == 0 {
		t.Fatal("unlocked access accepted")
	}
	g.Write(12, g.Read(8, 4), 4)
	g.Write(16, 0xf0014, 4)
	if g.Read(20, 4) != 0x224 || g.Read(16, 4)&(1<<30) != 0 {
		t.Fatal("wrong chip identity")
	}
	g.Write(20, 0x21c, 4)
	g.Write(16, 0x800f0014, 4)
	if g.Read(16, 4)&(1<<30) == 0 {
		t.Fatal("chip register write accepted")
	}
	g.Write(16, 0xf0014, 4)
	if g.Read(20, 4) != 0x224 {
		t.Fatal("identity changed")
	}
	for _, space := range []uint64{1, 3, 4, 10} {
		g.Write(4, space, 2)
		if g.Read(4, 4)&(1<<29) != 0 {
			t.Fatal("unsupported space advertised")
		}
	}
	g.Reset()
	if g.Read(12, 4) != 0 {
		t.Fatal("reset retained semaphore")
	}
	g.Write(4, 2, 2)
	g.Write(12, 1, 4)
	g.Write(16, 0xf0014, 4)
	if g.Read(20, 4) != 0x224 {
		t.Fatal("reset changed chip")
	}
}

func TestPrebootSpaceAuthorityAndReset(t *testing.T) {
	g := New(0x224)
	reads, writes := 0, 0
	g.PrebootRead = func(a uint32) uint32 { reads++; return a ^ 0xa5a5 }
	g.Write(4, 4, 2)
	if g.Read(4, 4)&(1<<29) != 0 {
		t.Fatal("partial handler advertised")
	}
	g.PrebootWrite = func(a, v uint32) {
		if a != 0x14 || v != 0x200 {
			t.Fatalf("write %#x=%#x", a, v)
		}
		writes++
	}
	if g.Read(4, 4)&(1<<29) == 0 {
		t.Fatal("preboot missing")
	}
	g.Write(16, 0x1fc, 4)
	if reads != 0 {
		t.Fatal("unlocked read")
	}
	g.Write(12, 1, 4)
	g.Write(16, 0x1fc, 4)
	if reads != 1 || g.Read(20, 4) != 0x1fc^0xa5a5 {
		t.Fatal("read routing")
	}
	g.Write(20, 0x200, 4)
	g.Write(16, 0x80000014, 4)
	if writes != 1 {
		t.Fatal("write routing")
	}
	g.Reset()
	g.Write(4, 4, 2)
	g.Write(16, 0x1fc, 4)
	if reads != 1 {
		t.Fatal("reset retained lock")
	}
	g.Write(12, 1, 4)
	g.Write(16, 0x1fc, 4)
	if reads != 2 {
		t.Fatal("reset lost handler")
	}
}
