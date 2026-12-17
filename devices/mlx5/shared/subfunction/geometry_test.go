// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package subfunction

import "testing"

func TestGeometryMapsRequiredSFWindowsAndRejectsUnusedSpace(t *testing.T) {
	g := Geometry{Count: 20, LogSizeKiB: 14}
	if err := g.Validate(); err != nil {
		t.Fatal(err)
	}
	if g.Stride() != 16<<20 {
		t.Fatal(g.Stride())
	}
	for n := uint16(0); n < 20; n++ {
		slot, local, ok := g.Slot(uint64(n)*g.Stride() + 0x100)
		if !ok || slot != n || local != 0x100 {
			t.Fatal(slot, local, ok)
		}
	}
	if _, _, ok := g.Slot(20 * g.Stride()); ok {
		t.Fatal("unused slot mapped")
	}
	for _, bad := range []Geometry{{0, 10}, {64, 10}, {20, 9}, {20, 15}} {
		if bad.Validate() == nil {
			t.Fatal(bad)
		}
	}
}
