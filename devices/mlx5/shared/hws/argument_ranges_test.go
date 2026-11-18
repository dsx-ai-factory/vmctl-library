// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package hws

import (
	"math/rand"
	"testing"
)

func TestArgumentRangesCoreCapacity(t *testing.T) {
	var a ArgumentRanges
	reserved, ok := a.Allocate(9)
	if !ok {
		t.Fatal("reserved pool")
	}
	core, ok := a.Allocate(20)
	if !ok {
		t.Fatal("64 MiB core pool")
	}
	if len(a.ranges) != 2 {
		t.Fatal("index expanded into per-slot aliases")
	}
	if b, ok := a.Base(core + (1 << 20) - 1); !ok || b != core {
		t.Fatal("last slot lookup")
	}
	if a.Release(core + 1) {
		t.Fatal("interior release accepted")
	}
	if _, ok := a.Allocate(20); ok {
		t.Fatal("capacity exceeded")
	}
	if !a.Release(reserved) {
		t.Fatal("reserve release")
	}
	other, ok := a.Allocate(20)
	if !ok || other == core {
		t.Fatal("remaining capacity")
	}
	if _, ok := a.Allocate(0); ok {
		t.Fatal("full pool accepted allocation")
	}
	if !a.Release(core) || !a.Release(other) {
		t.Fatal("release")
	}
	full, ok := a.Allocate(ArgumentCountLog)
	if !ok {
		t.Fatal("full allocation after release")
	}
	if len(a.ranges) != 1 {
		t.Fatal("stale ranges")
	}
	a.Reset()
	if _, ok := a.Base(full); ok {
		t.Fatal("reset kept lookup")
	}
	if _, ok := a.Allocate(ArgumentCountLog + 1); ok {
		t.Fatal("oversized allocation")
	}
	if a.Release(0) {
		t.Fatal("zero release")
	}
}

func TestArgumentRangesFragmentation(t *testing.T) {
	var a ArgumentRanges
	rng := rand.New(rand.NewSource(20261106))
	allocations := map[uint32]uint32{}
	// Independent slot oracle verifies reuse, alignment and every range edge.
	slots := make([]uint32, 2*ArgumentSlots+1)
	for step := 0; step < 1200; step++ {
		if len(allocations) > 0 && rng.Intn(3) == 0 {
			// Select from the sorted index to keep the test deterministic.
			base := a.ranges[rng.Intn(len(a.ranges))].base
			count := allocations[base]
			if !a.Release(base) {
				t.Fatal("live range release")
			}
			for i := base; i < base+count; i++ {
				slots[i] = 0
			}
			delete(allocations, base)
		} else {
			log := byte(rng.Intn(12))
			count := uint32(1) << log
			base, ok := a.Allocate(log)
			if !ok {
				t.Fatal("unexpected exhaustion")
			}
			if base == 0 || base%count != 0 {
				t.Fatal("unaligned allocation")
			}
			for i := base; i < base+count; i++ {
				if slots[i] != 0 {
					t.Fatal("overlapping live allocations")
				}
				slots[i] = base
			}
			allocations[base] = count
		}
		for base, count := range allocations {
			for _, id := range []uint32{base - 1, base, base + count - 1, base + count} {
				got, ok := a.Base(id)
				if got != slots[id] || ok != (slots[id] != 0) {
					t.Fatalf("lookup %d: %d/%v want %d", id, got, ok, slots[id])
				}
			}
		}
	}
	if _, ok := a.Base(^uint32(0)); ok {
		t.Fatal("out-of-range index")
	}
}

func TestRestoreExactArgumentRangesAndRejectOverlap(t *testing.T) {
	var a ArgumentRanges
	if err := a.Restore(8, 4); err != nil {
		t.Fatal(err)
	}
	if err := a.Restore(2, 2); err != nil {
		t.Fatal(err)
	}
	if base, ok := a.Base(11); !ok || base != 8 {
		t.Fatal("lost interior alias", base, ok)
	}
	for _, r := range [][2]uint32{{0, 1}, {8, 4}, {10, 2}, {3, 2}, {16, 3}} {
		if err := a.Restore(r[0], r[1]); err == nil {
			t.Fatalf("accepted range %v", r)
		}
	}
	if base, ok := a.Allocate(1); !ok || base != 4 {
		t.Fatal("restore did not reserve exact ranges", base, ok)
	}
}
