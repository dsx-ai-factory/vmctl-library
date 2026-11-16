// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dma

import (
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/protocol"
	"testing"
)

func TestKeyBudgetReservesSlotsAndBacking(t *testing.T) {
	k := Keys{Contexts: map[uint32][]byte{}, Pages: map[uint32][]uint64{}}
	b := KeyBudget{Total: 4, Free: 2, TranslationBytes: 64}
	for i := 0; i < 2; i++ {
		id, ok := b.Next(k, true, 4)
		if !ok {
			t.Fatal("cache admission", i)
		}
		ctx := make([]byte, 64)
		protocol.Set(ctx, "mkc", "free", 1)
		k.Contexts[id] = ctx
		k.Pages[id] = make([]uint64, 4)
	}
	if _, ok := b.Next(k, true, 0); ok {
		t.Fatal("cache consumed reservation")
	}
	if _, ok := b.Next(k, false, 1); ok {
		t.Fatal("translation budget exceeded")
	}
	for i := 0; i < 2; i++ {
		id, ok := b.Next(k, false, 0)
		if !ok {
			t.Fatal("reserved admission")
		}
		k.Contexts[id] = make([]byte, 64)
	}
	if _, ok := b.Next(k, false, 0); ok {
		t.Fatal("total limit exceeded")
	}
	delete(k.Contexts, 1)
	delete(k.Pages, 1)
	if id, ok := b.Next(k, true, 4); !ok || id != 1 {
		t.Fatal("reclaimed budget", id, ok)
	}
	if _, ok := b.Next(k, true, ^uint64(0)); ok {
		t.Fatal("overflow admitted")
	}
}
