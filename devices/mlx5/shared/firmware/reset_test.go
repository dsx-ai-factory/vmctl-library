// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package firmware

import "testing"

func TestNoInBandResetInventoryNeverAcceptsReset(t *testing.T) {
	p := make([]byte, 8)
	if st, ok := NoInBandResetRegister(0x9028, false, p); !ok || st != 0 || !allZero(p) {
		t.Fatal(st, ok, p)
	}
	for _, p := range [][]byte{nil, make([]byte, 4), make([]byte, 12), {0, 0, 0, 0, 0, 0, 0, 1}} {
		if st, ok := NoInBandResetRegister(0x9028, false, p); !ok || st == 0 {
			t.Fatal("malformed read accepted", st, ok, p)
		}
	}
	for _, trigger := range []byte{0, 1, 2, 8, 0x40, 0xff} {
		p := make([]byte, 8)
		p[7] = trigger
		if st, ok := NoInBandResetRegister(0x9028, true, p); !ok || st == 0 {
			t.Fatal("reset accepted", trigger, st, ok)
		}
	}
	if st, ok := NoInBandResetRegister(0xffff, false, make([]byte, 8)); ok || st != 0 {
		t.Fatal("unknown register consumed")
	}
}
