// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"testing"
)

func TestSinglePFProfileDoesNotExposeBF3Control(t *testing.T) {
	m, _ := newTestModel(t)
	m.enabled, m.initialized = true, true
	caps := firmware(t, m, 0x100, make([]byte, 16), 4112)
	for _, name := range []string{"eswitch_manager", "vport_group_manager", "hairpin", "qos"} {
		if get(caps[16:], "cmd_hca_cap", name) != 0 {
			t.Fatalf("advertised %s", name)
		}
	}
	for _, name := range []string{"roce", "rc"} {
		if get(caps[16:], "cmd_hca_cap", name) != 1 {
			t.Fatalf("missing %s", name)
		}
	}
	for _, tc := range []struct {
		op, mod   uint16
		size, out int
		status    byte
	}{
		{0x113, 0, 16, 16, 2}, {0x740, 0, 16, 128, 2},
		{0xa00, 0x40, 16, 16, 3}, {0x940, 0, 16, 16, 3},
		{0x100, 8 << 1, 16, 4112, 2}, {0x100, 0x1b << 1, 16, 4112, 0},
	} {
		in := make([]byte, tc.size)
		binary.BigEndian.PutUint16(in[6:], tc.mod)
		if out := firmware(t, m, tc.op, in, tc.out); out[0] != tc.status {
			t.Fatalf("opcode %x mod %x: %x", tc.op, tc.mod, out[0])
		}
	}
	for _, kind := range []byte{3, 4} {
		in := make([]byte, 64)
		in[16] = kind
		if out := firmware(t, m, 0x930, in, 16); out[0] != 3 {
			t.Fatalf("accepted embedded-switch namespace %d", kind)
		}
	}
	if len(m.objects) != 0 || len(m.tables) != 0 || len(m.resources) != 0 || len(m.rdmaQPs) != 0 {
		t.Fatal("rejected BF3 commands allocated state")
	}
}

func TestEmbeddedPCCLocalRCCapability(t *testing.T) {
	m, _ := newTestModel(t)
	m.embedded = true
	caps := m.maximumCaps()
	if get(caps[:], "cmd_hca_cap", "rc") != 0 {
		t.Fatal("ordinary embedded RC")
	}
	m.pccReactionPoint = true
	caps = m.maximumCaps()
	if get(caps[:], "cmd_hca_cap", "rc") != 1 || get(caps[:], "cmd_hca_cap", "roce") != 0 {
		t.Fatal("local PCC RC capability")
	}
}
