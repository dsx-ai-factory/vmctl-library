// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"testing"
)

func TestPCCKeyCacheCannotStarvePhysicalRegistration(t *testing.T) {
	m, _, _ := packetFixture(t)
	m.pccReactionPoint = true
	caps := m.maximumCaps()
	if uint64(1)<<get(caps[:], "cmd_hca_cap", "log_max_mkey") != uint64(m.mkeyBudget().Total) {
		t.Fatal("key capacity discovery mismatch")
	}
	in := make([]byte, 272)
	ctx := in[16:80]
	for name, v := range map[string]uint64{"free": 1, "umr_en": 1, "lr": 1, "access_mode_1_0": 1, "qpn": 0xffffff, "mkey_7_0": 17, "pd": 1, "translations_octword_size": 2, "log_page_size": 12} {
		set(ctx, "mkc", name, v)
	}
	var first uint32
	for i := uint32(0); i < m.mkeyBudget().Free; i++ {
		id := mustCommand(t, m, 0x200, in)
		if i == 0 {
			first = id
		}
	}
	ownerStatus(t, m, 0x200, in, 16, 0xf)
	physical := make([]byte, 272)
	for name, v := range map[string]uint64{"lr": 1, "length64": 1, "qpn": 0xffffff, "mkey_7_0": 18, "pd": 1} {
		set(physical[16:80], "mkc", name, v)
	}
	id := mustCommand(t, m, 0x200, physical)
	if !m.keyAllows(id<<8|18, 1, false) || m.keyAllows(first<<8|17, 1, false) {
		t.Fatal("physical/cache permissions")
	}
	destroy := make([]byte, 16)
	binary.BigEndian.PutUint32(destroy[8:], first)
	mustCommand(t, m, 0x202, destroy)
	if id := mustCommand(t, m, 0x200, in); id != first {
		t.Fatal("cache slot not reclaimed", id, first)
	}
}
