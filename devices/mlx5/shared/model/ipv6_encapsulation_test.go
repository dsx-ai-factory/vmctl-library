// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package model

import "testing"

func TestIPv6VXLANArgumentExtent(t *testing.T) {
	m, _ := newTestModel(t)
	if got := m.general2Caps()[20]; got != 70 {
		t.Fatalf("insertion limit %d, want 70", got)
	}
	base, ok := m.hwsArguments.Allocate(1)
	if !ok {
		t.Fatal("argument allocation")
	}
	arg := &hwsLeaf{owner: 7, count: 2, argData: make([]byte, 128)}
	arg.context[19] = 19
	m.hwsLeaves[resourceKey{hwsARG, base}] = arg
	pd := uint32(19)
	if !m.validHeaderInsertBinding(7, base, 0, 70, &pd) {
		t.Fatal("two-slot IPv6 template rejected")
	}
	for _, c := range []struct {
		uid                   uint16
		aid, offset, size, pd uint32
	}{
		{8, base, 0, 70, 19}, {7, base, 0, 70, 20},
		{7, base, 1, 70, 19}, {7, base + 1, 0, 70, 19},
		{7, base, 0, 68, 19}, {7, base, 0, 72, 19},
	} {
		if m.validHeaderInsertBinding(c.uid, c.aid, c.offset, c.size, &c.pd) {
			t.Fatalf("invalid binding accepted: %+v", c)
		}
	}
	arg.argData = arg.argData[:69]
	if m.validHeaderInsertBinding(7, base, 0, 70, &pd) {
		t.Fatal("truncated two-slot template accepted")
	}
}
