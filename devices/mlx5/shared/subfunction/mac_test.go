// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package subfunction

import "testing"

func TestMACSeparatesAdjacentParents(t *testing.T) {
	a := [6]byte{2, 0, 0, 9, 0x50, 0x81}
	b := [6]byte{2, 0, 0, 9, 0x50, 0x82}
	seen := make(map[[6]byte]bool)
	for _, parent := range [][6]byte{a, b} {
		for slot := uint16(0); slot < 63; slot++ {
			mac := MAC(parent, 0x8000+slot)
			if seen[mac] {
				t.Fatalf("parent %x slot %d duplicates SF MAC %x", parent, slot, mac)
			}
			if mac[0]&3 != 2 {
				t.Fatalf("SF MAC %x must be locally administered and unicast", mac)
			}
			seen[mac] = true
			if again := MAC(parent, 0x8000+slot); again != mac {
				t.Fatalf("SF MAC changed: %x -> %x", mac, again)
			}
		}
	}
}

func TestMACSeparatesFourPlanePhysicalFunctions(t *testing.T) {
	host := [6]byte{2, 0, 0, 9, 0, 1}
	physical := make(map[[6]byte]bool)
	var managers [][6]byte
	for plane := byte(0); plane < 4; plane++ {
		pf := host
		pf[5] ^= (plane & 1) << 6
		pf[4] ^= (plane >> 1) << 7
		physical[pf] = true
		pf[5] ^= 0x80
		physical[pf] = true
		managers = append(managers, pf)
	}
	seen := make(map[[6]byte]bool)
	for plane, parent := range managers {
		for slot := uint16(0); slot < 63; slot++ {
			mac := MAC(parent, 0x8000+slot)
			if physical[mac] {
				t.Fatalf("plane %d slot %d duplicates physical MAC %x", plane, slot, mac)
			}
			if seen[mac] {
				t.Fatalf("plane %d slot %d duplicates SF MAC %x", plane, slot, mac)
			}
			seen[mac] = true
		}
	}
}

// Pin the derivation so future refactors do not silently change guest identities.
func TestMACKnownIdentities(t *testing.T) {
	for _, tc := range []struct {
		parent   [6]byte
		function uint16
		want     [6]byte
	}{
		{[6]byte{0x2, 0x0, 0x0, 0x9, 0x50, 0x81}, 0x8000, [6]byte{0x52, 0x4e, 0xaa, 0xe4, 0x2e, 0x1e}},
		{[6]byte{0x2, 0x0, 0x0, 0x9, 0x50, 0x82}, 0x803e, [6]byte{0x5e, 0xbb, 0xf0, 0xf2, 0x8e, 0xfe}},
		{[6]byte{0x0, 0x12, 0x34, 0x56, 0x78, 0xff}, 0x8000, [6]byte{0xb2, 0xae, 0x14, 0xd6, 0x78, 0x86}},
		{[6]byte{0x2, 0x12, 0x34, 0x56, 0x78, 0xff}, 0x8000, [6]byte{0x9e, 0x42, 0x6f, 0x52, 0x8, 0x7c}},
	} {
		if got := MAC(tc.parent, tc.function); got != tc.want {
			t.Errorf("parent %x function %x: MAC %x, want %x", tc.parent, tc.function, got, tc.want)
		}
	}
}
