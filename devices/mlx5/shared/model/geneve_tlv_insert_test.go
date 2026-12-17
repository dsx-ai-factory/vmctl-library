// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package model

import "testing"

func TestGeneveTLVAdvertisedBoundAndBinding(t *testing.T) {
	m, _ := newTestModel(t)
	if got := m.general2Caps()[20]; got != 70 {
		t.Fatalf("insertion limit%d, want70", got)
	}
	base, ok := m.hwsArguments.Allocate(0)
	if !ok {
		t.Fatal("argument allocation")
	}
	arg := &hwsLeaf{owner: 7, count: 1, argData: make([]byte, 58)}
	arg.context[19] = 19
	m.hwsLeaves[resourceKey{hwsARG, base}] = arg
	pd := uint32(19)
	if !m.validHeaderInsertBinding(7, base, 0, 58, &pd) {
		t.Fatal("58-byte binding rejected")
	}
	for _, c := range []struct {
		uid              uint16
		offset, size, pd uint32
	}{{8, 0, 58, 19}, {7, 1, 58, 19}, {7, 0, 56, 19}, {7, 0, 62, 19}, {7, 0, 58, 20}} {
		if m.validHeaderInsertBinding(c.uid, base, c.offset, c.size, &c.pd) {
			t.Fatalf("invalid binding accepted%+v", c)
		}
	}
	arg.argData = arg.argData[:57]
	if m.validHeaderInsertBinding(7, base, 0, 58, &pd) {
		t.Fatal("truncated argument accepted")
	}
}
