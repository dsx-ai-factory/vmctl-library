// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/limits"
	"testing"
)

func TestFDBVLANAndCounterForwarding(t *testing.T) {
	m, _, host, wire := managedFixture(t)
	table, group := managedTable(t, m, 4, true, false)
	counter := mustCommand(t, m, 0x939, make([]byte, 16))
	rule := func(index uint32, source uint16, destination uint32, action uint64, vlan uint32) []byte {
		in := managedRule(table, group, index, 4, source, 0, 4, 0, destination)
		in = append(in, make([]byte, 8)...)
		set(in[64:], "flow_context", "action", action|8)
		set(in[64:], "flow_context", "push_vlan", uint64(vlan))
		set(in[64:], "flow_context", "flow_counter_list_size", 1)
		binary.BigEndian.PutUint32(in[840:], counter)
		return in
	}
	push := rule(0, hostVport, uplinkVport, 4|0x100, 0x8100b123)
	mustCommand(t, m, 0x936, push)
	mustCommand(t, m, 0x936, rule(1, uplinkVport, hostVport, 4|0x80, 0))
	frame := ethernetFrame()
	original := bytes.Clone(frame)
	host.rx = append(host.rx, frame)
	m.ForwardManaged()
	want := append(bytes.Clone(frame[:12]), 0x81, 0, 0xb1, 0x23)
	want = append(want, frame[12:]...)
	if len(wire.tx) != 1 || !bytes.Equal(wire.tx[0], want) || !bytes.Equal(frame, original) {
		t.Fatal("push or input mutation")
	}
	wire.rx = append(wire.rx, bytes.Clone(wire.tx[0]))
	m.ForwardManaged()
	if len(host.tx) != 1 || !bytes.Equal(host.tx[0], frame) {
		t.Fatal("pop")
	}
	c := m.flowCounters[counter]
	if c.packets != 2 || c.octets != uint64(2*len(frame)+4) {
		t.Fatal("FDB hit counters", c)
	}
	free := make([]byte, 16)
	binary.BigEndian.PutUint32(free[8:], counter)
	if firmware(t, m, 0x93a, free, 16)[0] != 6 {
		t.Fatal("freed referenced counter")
	}
	for _, mutate := range []func([]byte){
		func(in []byte) { set(in[64:], "flow_context", "push_vlan", 0x08000001) },
		func(in []byte) { set(in[64:], "flow_context", "push_vlan", 0x81000fff) },
		func(in []byte) { set(in[64:], "flow_context", "action", 4|8) },
		func(in []byte) { set(in[64:], "flow_context", "action", 4|8|0x800) },
		func(in []byte) { set(in[64:], "flow_context", "push_vlan_2", 0x81000001) },
		func(in []byte) { in[3] = 7 },
		func(in []byte) { binary.BigEndian.PutUint32(in[840:], counter+1) },
	} {
		in := bytes.Clone(push)
		in[7] = 1
		mutate(in)
		m.userContexts[7] = true
		if firmware(t, m, 0x936, in, 16)[0] == 0 {
			t.Fatal("invalid replacement accepted")
		}
	}
	host.rx = append(host.rx, bytes.Clone(frame))
	m.ForwardManaged()
	if len(wire.tx) != 2 || !bytes.Equal(wire.tx[1], want) {
		t.Fatal("rejected update changed rule")
	}
	oversized := make([]byte, limits.MaxFrame)
	copy(oversized, frame)
	host.rx = append(host.rx, oversized)
	m.ForwardManaged()
	if len(wire.tx) != 2 || c.packets != 4 {
		t.Fatal("oversized push not dropped/counted")
	}
	drop := managedRule(table, group, 0, 4, hostVport, 0, 2, 0, 0)
	drop = append(drop, make([]byte, 8)...)
	drop[7] = 1
	set(drop[64:], "flow_context", "action", 2|8)
	set(drop[64:], "flow_context", "flow_counter_list_size", 1)
	binary.BigEndian.PutUint32(drop[832:], counter)
	mustCommand(t, m, 0x936, drop)
	host.rx = append(host.rx, bytes.Clone(frame))
	m.ForwardManaged()
	if len(wire.tx) != 2 || c.packets != 5 {
		t.Fatal("matched DROP not counted")
	}
	m.Reset()
	if len(m.flowCounters) != 0 || len(m.tables) != 0 {
		t.Fatal("reset retained steering resources")
	}
}

func TestFDBVLANReparseAcrossTables(t *testing.T) {
	m, _, host, wire := managedFixture(t)
	first, firstGroup := managedTable(t, m, 4, true, false)
	create := make([]byte, 64)
	create[16] = 4
	set(create[24:], "flow_table_context", "level", 1)
	set(create[24:], "flow_table_context", "log_size", 3)
	second := mustCommand(t, m, 0x930, create)
	groupIn := make([]byte, 1024)
	groupIn[16] = 4
	binary.BigEndian.PutUint32(groupIn[20:], second)
	binary.BigEndian.PutUint32(groupIn[36:], 7)
	groupIn[63] = 3
	mask := section(groupIn, "create_flow_group_in", "match_criteria")
	set(mask, "fte_match_set_lyr_2_4", "first_vid", 0xfff)
	set(mask[64:], "fte_match_set_misc", "source_port", 0xffff)
	secondGroup := mustCommand(t, m, 0x933, groupIn)
	push := managedRule(first, firstGroup, 0, 4, hostVport, 0, 4, 1, second)
	set(push[64:], "flow_context", "action", 4|0x100)
	set(push[64:], "flow_context", "push_vlan", 0x81000123)
	mustCommand(t, m, 0x936, push)
	pop := managedRule(second, secondGroup, 0, 4, hostVport, 0, 4, 0, uplinkVport)
	set(pop[64:], "flow_context", "action", 4|0x80)
	set(section(pop[64:], "flow_context", "match_value"), "fte_match_set_lyr_2_4", "first_vid", 0x123)
	mustCommand(t, m, 0x936, pop)
	frame := ethernetFrame()
	host.rx = append(host.rx, bytes.Clone(frame))
	m.ForwardManaged()
	if len(wire.tx) != 1 || !bytes.Equal(wire.tx[0], frame) {
		t.Fatal("VLAN reparse lost header/source-port match or pop")
	}
	// The same action cannot be installed in a NIC TX table.
	tx, txGroup := managedTable(t, m, 1, false, false)
	invalid := managedRule(tx, txGroup, 0, 1, 0, 0, 1, 0, 0)
	mustCommand(t, m, 0x936, invalid)
	invalid[7] = 1
	set(invalid[64:], "flow_context", "action", 1|0x100)
	set(invalid[64:], "flow_context", "push_vlan", 0x81000123)
	if firmware(t, m, 0x936, invalid, 16)[0] != 3 {
		t.Fatal("NIC gained FDB VLAN actions")
	}
}

func TestFDBTwoTagActions(t *testing.T) {
	m, _, host, wire := managedFixture(t)
	table, group := managedTable(t, m, 4, true, false)
	push := managedRule(table, group, 0, 4, hostVport, 0, 4, 0, uplinkVport)
	set(push[64:], "flow_context", "action", 4|0x100|0x800)
	set(push[64:], "flow_context", "push_vlan", 0x8100a123)
	set(push[64:], "flow_context", "push_vlan_2", 0x88a80007)
	mustCommand(t, m, 0x936, push)
	pop := managedRule(table, group, 1, 4, uplinkVport, 0, 4, 0, hostVport)
	set(pop[64:], "flow_context", "action", 4|0x80|0x400)
	mustCommand(t, m, 0x936, pop)
	frame := ethernetFrame()
	host.rx = append(host.rx, bytes.Clone(frame))
	m.ForwardManaged()
	want := append(bytes.Clone(frame[:12]), 0x88, 0xa8, 0, 7, 0x81, 0, 0xa1, 0x23)
	want = append(want, frame[12:]...)
	if len(wire.tx) != 1 || !bytes.Equal(wire.tx[0], want) {
		t.Fatal("two-tag push order")
	}
	wire.rx = append(wire.rx, bytes.Clone(wire.tx[0]))
	m.ForwardManaged()
	if len(host.tx) != 1 || !bytes.Equal(host.tx[0], frame) {
		t.Fatal("two-tag pop")
	}
	pop[7] = 1
	set(pop[64:], "flow_context", "action", 4|0x400)
	if firmware(t, m, 0x936, pop, 16)[0] != 3 {
		t.Fatal("second pop without first accepted")
	}
	push[7] = 1
	set(push[64:], "flow_context", "push_vlan_2", 0x08000001)
	if firmware(t, m, 0x936, push, 16)[0] != 3 {
		t.Fatal("invalid second tag accepted")
	}
}

func TestFDBCounterBulkDiscoveryAndTeardown(t *testing.T) {
	m, _ := newTestModel(t)
	m.ConfigureFunction(true, true, 9, nil)
	m.enabled, m.initialized = true, true
	caps := m.maximumCaps()
	bulk := uint16(1 << get(caps[:], "cmd_hca_cap", "log_max_flow_counter_bulk"))
	if bulk < 4 || bulk > flowCounterBulk || (get(caps[:], "cmd_hca_cap", "max_flow_counter_31_16")<<16|get(caps[:], "cmd_hca_cap", "max_flow_counter_15_0")) != flowCounterLimit {
		t.Fatal("counter discovery cannot advance aligned stock queries")
	}
	first := mustCommand(t, m, 0x939, make([]byte, 16))
	second := mustCommand(t, m, 0x939, make([]byte, 16))
	m.flowCounters[first].packets = 11
	m.flowCounters[second].packets = 22
	// Stock starts at first & ~3. Its range must include both actual IDs.
	base := first &^ 3
	query := make([]byte, 32)
	binary.BigEndian.PutUint16(query[26:], bulk)
	binary.BigEndian.PutUint32(query[28:], base)
	out := firmware(t, m, 0x93b, query, 16+int(bulk)*16)
	if out[0] != 0 || binary.BigEndian.Uint64(out[16+int(first-base)*16:]) != 11 || binary.BigEndian.Uint64(out[16+int(second-base)*16:]) != 22 {
		t.Fatal("bulk response missed live counter")
	}
	binary.BigEndian.PutUint16(query[26:], bulk+1)
	if firmware(t, m, 0x93b, query, 16+int(bulk+1)*16)[0] != 3 {
		t.Fatal("accepted oversized bulk")
	}
	if firmware(t, m, 0x103, make([]byte, 16), 16)[0] != 6 {
		t.Fatal("live counters did not block teardown")
	}
	for _, id := range []uint32{first, second} {
		free := make([]byte, 16)
		binary.BigEndian.PutUint32(free[8:], id)
		mustCommand(t, m, 0x93a, free)
	}
	mustCommand(t, m, 0x103, make([]byte, 16))
	if m.initialized {
		t.Fatal("teardown retained initialization")
	}
}
