//go:build !connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"testing"
)

func budgetChain(t *testing.T, m *Model, length int, destination *uint32) uint32 {
	t.Helper()
	var next uint32
	for i := 0; i < length; i++ {
		table, group := ownedTable(t, m, 0, 4, 254)
		var rule []byte
		if i == 0 {
			if destination == nil {
				rule = managedRule(table, group, 0, 4, 0, 0, 2, 0, 0)
			} else {
				rule = managedRule(table, group, 0, 4, 0, 0, 4, 0, *destination)
			}
		} else {
			rule = managedRule(table, group, 0, 4, 0, 0, 4, 1, next)
		}
		set(rule, "set_fte_in", "ignore_flow_level", 1)
		mustCommand(t, m, 0x936, rule)
		next = table
	}
	return next
}
func budgetFork(t *testing.T, m *Model, children []uint32) uint32 {
	t.Helper()
	table, group := ownedTable(t, m, 0, 4, 254)
	in := steeringRequest(0, 832+8*len(children))
	in[16] = 4
	binary.BigEndian.PutUint32(in[20:], table)
	set(in, "set_fte_in", "ignore_flow_level", 1)
	set(in[64:], "flow_context", "group_id", uint64(group))
	set(in[64:], "flow_context", "action", 4)
	set(in[64:], "flow_context", "destination_list_size", uint64(len(children)))
	for i, id := range children {
		binary.BigEndian.PutUint32(in[832+i*8:], 1<<24|id)
	}
	mustCommand(t, m, 0x936, in)
	return table
}
func TestReplicationLateDestinationSurvivesSiblingWork(t *testing.T) {
	m, _, wire, _, _, _ := gtaFixture(t)
	children := make([]uint32, 16)
	out := uint32(uplinkVport)
	for i := range children {
		var dest *uint32
		if i == 15 {
			dest = &out
		}
		children[i] = budgetChain(t, m, 8, dest)
	}
	root := budgetFork(t, m, children)
	gtaRoot(t, m, root)
	m.forwardManaged(hostVport, 0, ethernetFrame())
	if len(wire.tx) != 1 {
		t.Fatalf("last destination received %d frames, want 1 after 15 independent nonmatching branches", len(wire.tx))
	}
}
func TestReplicationNestedLateDestinations(t *testing.T) {
	m, _, wire, _, _, _ := gtaFixture(t)
	forks := make([]uint32, 2)
	out := uint32(uplinkVport)
	for j := range forks {
		children := make([]uint32, 16)
		for i := range children {
			var dest *uint32
			if i == 15 {
				dest = &out
			}
			children[i] = budgetChain(t, m, 8, dest)
		}
		forks[j] = budgetFork(t, m, children)
	}
	gtaRoot(t, m, budgetFork(t, m, forks))
	m.forwardManaged(hostVport, 0, ethernetFrame())
	if len(wire.tx) != 2 {
		t.Fatalf("nested late destinations received %d frames, want 2", len(wire.tx))
	}
}

func TestReplicationPrefixCostIsNotReset(t *testing.T) {
	m, _, wire, _, _, _ := gtaFixture(t)
	out := uint32(uplinkVport)
	next := budgetFork(t, m, []uint32{budgetChain(t, m, 8, &out), budgetChain(t, m, 8, &out)})
	for range 60 {
		table, group := ownedTable(t, m, 0, 4, 254)
		rule := managedRule(table, group, 0, 4, 0, 0, 4, 1, next)
		set(rule, "set_fte_in", "ignore_flow_level", 1)
		mustCommand(t, m, 0x936, rule)
		next = table
	}
	gtaRoot(t, m, next)
	m.forwardManaged(hostVport, 0, ethernetFrame())
	if len(wire.tx) != 0 {
		t.Fatal("replication reset the prefix hop cost")
	}
}

func TestReplicationNestedWorkRemainsBounded(t *testing.T) {
	for _, length := range []int{1, 32} {
		t.Run(map[int]string{1: "branch_limit", 32: "visit_limit"}[length], func(t *testing.T) {
			m, _, wire, _, _, _ := gtaFixture(t)
			out := uint32(uplinkVport)
			leaves := make([]uint32, 16)
			var tail uint32
			if length > 1 {
				tail = budgetChain(t, m, length-1, &out)
			}
			for i := range leaves {
				if length == 1 {
					leaves[i] = budgetChain(t, m, 1, &out)
					continue
				}
				table, group := ownedTable(t, m, 0, 4, 254)
				rule := managedRule(table, group, 0, 4, 0, 0, 4, 1, tail)
				set(rule, "set_fte_in", "ignore_flow_level", 1)
				mustCommand(t, m, 0x936, rule)
				leaves[i] = table
			}
			forks := make([]uint32, 16)
			for i := range forks {
				forks[i] = budgetFork(t, m, leaves)
			}
			root := budgetFork(t, m, forks)
			frame := ethernetFrame()
			match, allowed, err := m.ingressMatchMetadata(hostVport, 0, frame, nil)
			if err != nil || !allowed {
				t.Fatalf("ingress: allowed=%v err=%v", allowed, err)
			}
			remaining := 64
			p := flowPacket{frame: frame, budget: &remaining}
			m.forwardManagedTable(root, match, &p, 0)
			if len(wire.tx) == 0 || len(wire.tx) >= 256 {
				t.Fatalf("nested output %d, want positive bounded subset", len(wire.tx))
			}
			if p.replication == nil || p.replication.visitsLeft != 0 {
				t.Fatal("nested fanout did not share its aggregate stop condition")
			}
			if length == 1 && p.replication.branchesLeft != 0 {
				t.Fatal("nested branch allowance was reset")
			}
			if length == 32 && p.replication.branchesLeft == 0 {
				t.Fatal("long paths should exhaust work before branch count")
			}
		})
	}
}
