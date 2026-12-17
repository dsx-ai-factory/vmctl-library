// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"math/bits"
	"testing"
)

func TestManagementMappedChipIdentityIsReadOnly(t *testing.T) {
	m, _ := newTestModel(t)
	check := func() {
		t.Helper()
		if got := bits.ReverseBytes32(uint32(m.Read(0xf0014, 4))); got != 0x224 {
			t.Fatalf("MFT mapped chip identity: %#x", got)
		}
		for _, read := range []struct {
			offset uint64
			size   uint32
		}{{0xf0015, 4}, {0xf0014, 8}, {0xf0014, 2}, {0xf0010, 4}, {0xf0018, 4}} {
			if got := m.Read(read.offset, read.size); got != 0 {
				t.Fatalf("unexpected adjacent/invalid read %#x/%d: %#x", read.offset, read.size, got)
			}
		}
	}
	check()
	writeBE(t, m, 0xf0014, 0xffffffff)
	check()
	m.Reset()
	check()
}
