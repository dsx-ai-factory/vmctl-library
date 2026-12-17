// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package nvconfig

import (
	"encoding/binary"
	"testing"
)

func TestEmbeddedCPUProfileFieldsAndOwnership(t *testing.T) {
	for _, tc := range []struct{ kind, word uint32 }{{0x0c, 1}, {0x0d, 1<<30 | 1<<25}} {
		profile, ok := EmbeddedCPU(tc.kind)
		if !ok || len(profile) != 16 || binary.BigEndian.Uint32(profile) != tc.word {
			t.Fatalf("wrong CPU profile %x", profile)
		}
		for _, v := range profile[4:] {
			if v != 0 {
				t.Fatal("reserved profile data set")
			}
		}
		profile[0] ^= 0xff
		next, _ := EmbeddedCPU(tc.kind)
		if binary.BigEndian.Uint32(next) != tc.word {
			t.Fatal("caller modified shared board defaults")
		}
	}
	if data, ok := EmbeddedCPU(0xffff); ok || data != nil {
		t.Fatal("unsupported TLV accepted")
	}
}
