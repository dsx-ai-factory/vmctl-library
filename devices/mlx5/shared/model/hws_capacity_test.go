// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"encoding/binary"
	"testing"
)

func TestHWSMultiportSTEBudgetAndReuse(t *testing.T) {
	m, _ := newTestModel(t)
	m.ConfigureFunction(true, true, 9, nil)
	m.ConfigureESwitchManager(true)
	m.enabled, m.initialized = true, true
	uid := steeringUID(t, m)
	// HBN's multiport matcher setup hit the 512K budget while requesting
	// another 16K FDB range. Exercise larger live demand through the mailbox.
	in := hwsRequest(uid, hwsSTE, 0, 144)
	in[12], in[33] = 14, 0xc
	var ids []uint32
	for i := 0; i < 64; i++ {
		out := ownerStatus(t, m, 0xa00, in, 16, 0)
		ids = append(ids, binary.BigEndian.Uint32(out[8:12]))
	}
	ownerStatus(t, m, 0xa00, in, 16, 0xf)
	// The increased budget remains bounded, and explicit destruction makes
	// its range available again without resetting the device or the owner.
	ownerStatus(t, m, 0xa03, hwsRequest(uid, hwsSTE, ids[0], 16), 16, 0)
	out := ownerStatus(t, m, 0xa00, in, 16, 0)
	if got := binary.BigEndian.Uint32(out[8:12]); got != ids[0] {
		t.Fatalf("reused STE base %d, want %d", got, ids[0])
	}
	for _, id := range ids {
		ownerStatus(t, m, 0xa03, hwsRequest(uid, hwsSTE, id, 16), 16, 0)
	}
	if len(m.hwsLeaves) != 0 || len(m.retiredSlots) != 0 {
		t.Fatalf("STE teardown leaked live=%d retired=%d", len(m.hwsLeaves), len(m.retiredSlots))
	}
}
