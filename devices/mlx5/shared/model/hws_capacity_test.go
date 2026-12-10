// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package model

import (
	"encoding/binary"
	"testing"
)

func TestHWSMultiportSTCBudgetAndReuse(t *testing.T) {
	m, _ := newTestModel(t)
	configureTestResourceLimits(t, m, map[string]string{"max_stc": "16384"})
	m.ConfigureFunction(true, true, 9, nil)
	m.ConfigureESwitchManager(true)
	m.enabled, m.initialized = true, true
	owners := []uint16{steeringUID(t, m), steeringUID(t, m)}
	var ids []uint32
	// Stock DOCA requests 1024-slot action pools across owners and domains.
	// Sixteen live pools must fit in the shared 16K budget.
	for i := 0; i < 16; i++ {
		in := hwsRequest(owners[i%2], hwsSTC, 0, 144)
		in[12], in[33] = 10, byte(i%2)
		out := ownerStatus(t, m, 0xa00, in, 16, 0)
		ids = append(ids, binary.BigEndian.Uint32(out[8:12]))
	}
	in := hwsRequest(owners[0], hwsSTC, 0, 144)
	in[12] = 10
	ownerStatus(t, m, 0xa00, in, 16, 0xf)
	ownerStatus(t, m, 0xa03, hwsRequest(owners[0], hwsSTC, ids[0], 16), 16, 0)
	out := ownerStatus(t, m, 0xa00, in, 16, 0)
	if got := binary.BigEndian.Uint32(out[8:12]); got != ids[0] {
		t.Fatalf("reused STC base %d, want %d", got, ids[0])
	}
	for i, id := range ids {
		ownerStatus(t, m, 0xa03, hwsRequest(owners[i%2], hwsSTC, id, 16), 16, 0)
	}
	if len(m.hwsLeaves) != 0 || len(m.retiredSlots) != 0 {
		t.Fatalf("STC teardown leaked live=%d retired=%d", len(m.hwsLeaves), len(m.retiredSlots))
	}
}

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
