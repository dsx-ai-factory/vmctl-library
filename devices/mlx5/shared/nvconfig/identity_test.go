// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package nvconfig

import (
	"encoding/binary"
	"testing"
)

func TestIdentityReadbackAndWriteRejection(t *testing.T) {
	mac := [6]byte{2, 0, 0, 1, 0, 2}
	guid := uint64(0x020000010002)
	lookup := func(kind uint32) (FixedProfile, bool) { return Identity(kind, mac, guid) }
	for _, access := range []uint32{0, 1 << 20, 1 << 22} {
		p := testTLV(2, 64)
		binary.BigEndian.PutUint32(p, binary.BigEndian.Uint32(p)|access)
		if st, ok := FixedRegister(true, 0x9024, false, p, lookup); !ok || st != 0 {
			t.Fatalf("read %x: %d %v", access, st, ok)
		}
		if got := binary.BigEndian.Uint64(p[12:20]); got != guid {
			t.Fatalf("MAC=%x", got)
		}
		if got := binary.BigEndian.Uint64(p[20:28]); got != guid {
			t.Fatalf("GUID=%x", got)
		}
	}
	for _, kind := range []uint32{2, 3} {
		p := testTLV(kind, 64)
		if st, _ := FixedRegister(true, 0x9024, true, p, lookup); st == 0 {
			t.Fatal("identity write accepted")
		}
		p = make([]byte, 8)
		binary.BigEndian.PutUint32(p, kind)
		if st, _ := FixedRegister(true, 0x9030, false, p, lookup); st != 0 || binary.BigEndian.Uint32(p[4:]) != 1 {
			t.Fatal("identity capability is not read-only")
		}
	}
}
