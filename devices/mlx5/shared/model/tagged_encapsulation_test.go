// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import "testing"

func TestTaggedVXLANAdvertisedBound(t *testing.T) {
	m, _ := newTestModel(t)
	caps := m.general2Caps()
	if caps[20] < 54 {
		t.Fatalf("advertised encapsulation bound%d cannot insert54-byte tagged header", caps[20])
	}
}

func TestTaggedVXLANArgumentBounds(t *testing.T) {
	m, _ := newTestModel(t)
	base, ok := m.hwsArguments.Allocate(0)
	if !ok {
		t.Fatal("argument allocation")
	}
	arg := &hwsLeaf{owner: 7, count: 1, argData: make([]byte, 54)}
	arg.context[19] = 19
	m.hwsLeaves[resourceKey{hwsARG, base}] = arg
	pd := uint32(19)
	if !m.validHeaderInsertBinding(7, base, 0, 54, &pd) {
		t.Fatal("valid tagged header binding rejected")
	}
	for _, c := range []struct {
		uid              uint16
		offset, size, pd uint32
	}{{8, 0, 54, 19}, {7, 1, 54, 19}, {7, 0, 52, 19}, {7, 0, 54, 20}} {
		if m.validHeaderInsertBinding(c.uid, base, c.offset, c.size, &c.pd) {
			t.Fatalf("invalid binding accepted %+v", c)
		}
	}
	arg.argData = arg.argData[:53]
	if m.validHeaderInsertBinding(7, base, 0, 54, &pd) {
		t.Fatal("truncated tagged header accepted")
	}
	if !m.validHeaderInsertBinding(7, base, 0, 50, &pd) {
		t.Fatal("plain header binding regressed")
	}
}
