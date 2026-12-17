// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import "testing"

func TestPortChangeFullEQIndependentDeliveryAndPartialRecovery(t *testing.T) {
	m, mem := newTestModel(t)
	id := createTestEQ(t, m)
	m.embedded = true
	m.SetPacketLink(&testLink{})
	eq := m.eqs[id]
	eq.mask[0] = 1 << 9
	eq.armed = true
	other := *eq
	other.Pages = []uint64{0x21000}
	m.eqs[2] = &other
	unsubscribed := *eq
	unsubscribed.mask[0] = 1 << 14
	unsubscribed.Pages = []uint64{0x22000}
	m.eqs[3] = &unsubscribed
	eq.producer = 4
	for _, admin := range []byte{0, 2} {
		if out := firmware(t, m, 0x751, localStateRequest(1, admin, true), 16); out[0] != 0 {
			t.Fatal("full EQ rejected policy", out)
		}
	}
	if !m.linkUp() || len(m.portChangePending) != 1 || eq.producer != 4 || other.producer != 2 || unsubscribed.producer != 0 {
		t.Fatal("policy/independent delivery")
	}
	if mem.data[0x21003] != 1 || mem.data[0x21043] != 4 {
		t.Fatal("uncongested EQ order")
	}
	n := &eventCount{}
	m.SetNotifier(n)
	t.Cleanup(m.Reset)
	if err := m.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	if m.completionRetry == nil || other.producer != 2 {
		t.Fatal("missing retry or duplicate")
	}
	// One freed entry must deliver DOWN and retain UP for a later retry.
	eq.consumer = 1
	if err := m.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	if eq.producer != 5 || mem.data[0x20001] != 9 || mem.data[0x20003] != 1 || mem.data[0x20028] != 0x10 || m.pending&(1<<3) == 0 {
		t.Fatal("DOWN publication or IRQ")
	}
	pending := m.portChangePending[id]
	if pending == nil || pending.down || !pending.up {
		t.Fatal("partial recovery lost UP")
	}
	eq.consumer = 2
	if err := m.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	if eq.producer != 6 || mem.data[0x20043] != 4 || other.producer != 2 || len(m.portChangePending) != 0 || m.completionRetry != nil {
		t.Fatal("UP recovery/duplicates/timer")
	}
}

func TestPortChangeCoalescingPreservesDisruptionAndLatestState(t *testing.T) {
	for _, tc := range []struct {
		initial      byte
		admins, want []byte
	}{
		{2, []byte{0}, []byte{1}},
		{2, []byte{0, 2}, []byte{1, 4}},
		{2, []byte{0, 2, 0}, []byte{1}},
		{2, []byte{0, 2, 0, 2}, []byte{1, 4}},
		{2, []byte{2, 2}, nil},
		{0, []byte{2}, []byte{4}},
		{0, []byte{2, 0}, []byte{1}},
		{0, []byte{2, 0, 2}, []byte{1, 4}},
	} {
		m, mem := newTestModel(t)
		id := createTestEQ(t, m)
		m.embedded = true
		m.port.eswAdmin = tc.initial
		m.SetPacketLink(&testLink{})
		eq := m.eqs[id]
		eq.mask[0] = 1 << 9
		eq.producer = 4
		for _, admin := range tc.admins {
			mustCommand(t, m, 0x751, localStateRequest(1, admin, true))
		}
		eq.consumer = 4
		if err := m.HandleEvents(); err != nil {
			t.Fatal(err)
		}
		if eq.producer != 4+uint32(len(tc.want)) || len(m.portChangePending) != 0 {
			t.Fatal("wrong event count", tc.admins)
		}
		for i, subtype := range tc.want {
			if mem.data[0x20003+i*64] != subtype {
				t.Fatal("wrong event order", tc.admins)
			}
		}
	}
}

func TestPortChangeRetirementResetAndHostGrant(t *testing.T) {
	m, _ := newTestModel(t)
	id := createTestEQ(t, m)
	m.managedHost = true
	m.hostEnabled = true
	m.hostAdmin = 2
	m.SetPacketLink(&testLink{})
	eq := m.eqs[id]
	eq.mask[0] = 1 << 9
	eq.producer = 4
	if err := m.SetHostControl(false, 2); err != nil {
		t.Fatal("host grant full EQ", err)
	}
	if err := m.SetHostControl(true, 2); err != nil {
		t.Fatal("host recovery full EQ", err)
	}
	if len(m.portChangePending) != 1 {
		t.Fatal("host notification missing")
	}
	replacement := *eq
	replacement.producer = 0
	m.eqs[id] = &replacement
	if err := m.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	if replacement.producer != 0 || len(m.portChangePending) != 0 {
		t.Fatal("retired EQ redirected DMA")
	}
	replacement.producer = 4
	if err := m.SetHostControl(false, 2); err != nil {
		t.Fatal(err)
	}
	if len(m.portChangePending) != 1 {
		t.Fatal("replacement subscription missing")
	}
	m.SetNotifier(&eventCount{})
	if err := m.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	m.Reset()
	if len(m.portChangePending) != 0 || m.completionRetry != nil {
		t.Fatal("reset retained event/timer")
	}
}
