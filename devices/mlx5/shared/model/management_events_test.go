// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import "testing"

func TestFunctionChangeEventInventoryAndBackpressure(t *testing.T) {
	m, mem := newTestModel(t)
	id := createTestEQ(t, m)
	m.embedded = true
	m.hostGate = func(bool) {}
	eq := m.eqs[id]
	eq.mask[0] = 1 << 14
	eq.armed = true
	second := *eq
	second.Pages = []uint64{0x21000}
	m.eqs[2] = &second
	third := *eq
	third.mask[0] = 1 << 13
	third.Pages = []uint64{0x22000}
	m.eqs[3] = &third
	eq.producer = 4
	// Commands target the host PF; both the event and QUERY_ESW_FUNCTIONS
	// describe the same manager-owned HCA grant.
	for _, op := range []uint16{opEnableHCA, opDisableHCA, opEnableHCA} {
		if out := firmware(t, m, op, make([]byte, 16), 16); out[0] != 0 {
			t.Fatal("host gate command", out[0])
		}
	}
	inventory := firmware(t, m, 0x740, make([]byte, 16), 128)
	if inventory[0] != 0 || inventory[17]&1 != 0 {
		t.Fatal("inventory did not converge")
	}
	if err := m.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	if len(m.functionChangePending) != 1 || eq.producer != 4 || second.producer != 1 || third.producer != 0 {
		t.Fatal("coalescing/subscription/full EQ")
	}
	if mem.data[0x21001] != 0xe || !allZero(mem.data[0x21020:0x2103f]) {
		t.Fatal("event type/payload")
	}
	eq.consumer = 4
	if err := m.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	if eq.producer != 5 || second.producer != 1 || len(m.functionChangePending) != 0 || mem.data[0x20001] != 0xe || m.pending&(1<<3) == 0 {
		t.Fatal("retry/interrupt/duplicate")
	}
	m.setHostGate(true)
	m.setRemoteAdmin(0)
	if err := m.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	if eq.producer != 5 {
		t.Fatal("unchanged inventory emitted event")
	}
	m.setHostGate(false)
	inventory = firmware(t, m, 0x740, make([]byte, 16), 128)
	if inventory[17]&1 != 1 {
		t.Fatal("disabled inventory")
	}
	if err := m.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	if eq.producer != 6 || second.producer != 2 {
		t.Fatal("later change lost")
	}
}

func TestManagementEventsRetirementResetAndRole(t *testing.T) {
	m, _ := newTestModel(t)
	id := createTestEQ(t, m)
	eq := m.eqs[id]
	eq.mask[0] = 1 << 14
	// A host model does not originate ECPF inventory events.
	m.setHostGate(true)
	if len(m.functionChangePending) != 0 {
		t.Fatal("host originated event")
	}
	m.embedded = true
	eq.producer = 4
	m.setHostGate(false)
	replacement := *eq
	replacement.producer = 0
	m.eqs[id] = &replacement
	if err := m.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	if replacement.producer != 0 || len(m.functionChangePending) != 0 {
		t.Fatal("retired EQ redirected DMA")
	}
	m.setHostGate(true)
	if len(m.functionChangePending) != 1 {
		t.Fatal("new EQ not subscribed")
	}
	m.Reset()
	if len(m.functionChangePending) != 0 {
		t.Fatal("reset retained notification")
	}
}
