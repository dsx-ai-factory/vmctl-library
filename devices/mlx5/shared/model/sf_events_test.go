// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"slices"
	"testing"
)

func TestSFEventBackpressureDMAAndQueueReuse(t *testing.T) {
	m, mem := sfManager(t)
	id := createTestEQ(t, m)
	first := m.eqs[id]
	first.mask[0] = 1 << 15
	second := *first
	second.Pages = slices.Clone(first.Pages)
	second.Pages[0] = 0x21000
	second.producer = 4
	m.eqs[2] = &second
	arm := sfRequest(SFBaseID, 32)
	arm[15], arm[16] = 1, 0x80
	mustCommand(t, m, opModifyVHCA, arm)
	mustCommand(t, m, opAllocSF, sfRequest(SFBaseID, 16))
	if first.producer != 1 || len(m.sfEvents[SFBaseID]) != 1 {
		t.Fatal("full EQ lost pending event")
	}
	mem.failWrite = 0x21000
	second.consumer = 4
	if err := m.notifySFState(SFBaseID); err == nil {
		t.Fatal("DMA failure hidden")
	}
	if first.producer != 1 || !m.sfs[0].Armed {
		t.Fatal("successful EQ duplicated or pending event consumed")
	}
	mem.failWrite = ^uint64(0)
	if err := m.notifySFState(SFBaseID); err != nil {
		t.Fatal(err)
	}
	if first.producer != 1 || second.producer != 5 || len(m.sfEvents) != 0 {
		t.Fatal("retry failed")
	}
	// Reusing the numeric EQ ID must not redirect an already latched event.
	second.producer = second.consumer + 4
	mustCommand(t, m, opModifyVHCA, arm)
	mustCommand(t, m, opEnableHCA, sfRequest(SFBaseID, 16))
	replacement := second
	replacement.producer, replacement.consumer = 0, 0
	m.eqs[2] = &replacement
	if err := m.notifySFState(SFBaseID); err != nil {
		t.Fatal(err)
	}
	if replacement.producer != 0 || len(m.sfEvents) != 0 {
		t.Fatal("pending event redirected into reused EQ")
	}
}

func TestSFPortNotificationUsesRootCallback(t *testing.T) {
	m, mem := sfManager(t)
	request := sfRequest(SFBaseID, 16)
	mustCommand(t, m, opAllocSF, request)
	mustCommand(t, m, opEnableHCA, request)
	child := m.sfs[0].model
	mustCommand(t, child, opEnableHCA, make([]byte, 16))
	eqid := createTestEQ(t, child)
	eq := child.eqs[eqid]
	eq.mask[0] = 1 << 9
	child.queuePortChange(false)
	if !m.sfEventsPending() {
		t.Fatal("child event absent from root retry state")
	}
	mem.failWrite = 0x20000
	if err := m.HandleEvents(); err == nil {
		t.Fatal("child event DMA failure hidden")
	}
	if !m.sfEventsPending() {
		t.Fatal("child event lost on DMA failure")
	}
	mem.failWrite = ^uint64(0)
	if err := m.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	if eq.producer != 1 || m.sfEventsPending() || mem.data[0x20001] != 9 || mem.data[0x20003] != 1 {
		t.Fatal("root callback did not deliver child DOWN event")
	}
}
