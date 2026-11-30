// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import "testing"

func TestPCCFlowGenerationOwnership(t *testing.T) {
	f, err := NewPCCFlowTags(2)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := f.Allocate()
	b, _ := f.Allocate()
	if a != 0x2001 || b != 0x2002 {
		t.Fatal(a, b)
	}
	if _, err := f.Allocate(); err != ErrLimit {
		t.Fatal(err)
	}
	if err := f.Release(a); err != nil {
		t.Fatal(err)
	}
	c, err := f.Allocate()
	if err != nil || c != 0x4001 {
		t.Fatal(c, err)
	}
	if err := f.Release(a); err != ErrPermission {
		t.Fatal("stale release", err)
	}
	if err := f.Release(c); err != nil {
		t.Fatal(err)
	}
	f.generations[0] = (1 << 19) - 1
	if _, err := f.Allocate(); err != ErrLimit {
		t.Fatal("generation wrapped", err)
	}
}
