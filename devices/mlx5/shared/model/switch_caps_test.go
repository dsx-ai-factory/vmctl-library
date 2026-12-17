// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"testing"
)

func TestSwitchCapabilityDiscovery(t *testing.T) {
	m, _ := newTestModel(t)
	m.enabled, m.embedded = true, true
	m.userContexts[7] = true
	for _, group := range []byte{8, 9} {
		in := make([]byte, 16)
		in[7] = group * 2
		maximum := firmware(t, m, 0x100, in, 4112)
		in[7]++
		in[3] = 7
		current := firmware(t, m, 0x100, in, 4112)
		if maximum[0] != 0 || !bytes.Equal(maximum, current) {
			t.Fatal("current/max or DEVX mismatch", group)
		}
		if group == 9 {
			expected := make([]byte, 4112)
			expected[16], expected[17], expected[19] = 0x50, 0x80, 0x40
			if !bytes.Equal(current, expected) {
				t.Fatal("unsupported eswitch capability")
			}
		} else {
			if current[16] != 1 || !allZero(current[17:80]) || !allZero(current[208:]) {
				t.Fatal("unsupported metadata mask, egress ACL or HWS")
			}
			acl := current[144:208]
			for name, value := range map[string]uint64{"ft_support": 1, "max_ft_level": 128, "log_max_modify_header_context": 6, "max_modify_header_actions": 1, "flow_counter": 0, "push_vlan": 0} {
				if get(acl, "flow_table_prop_layout", name) != value {
					t.Fatal("ingress cap", name)
				}
			}
			p := current[80:144]
			for name, value := range map[string]uint64{"log_max_ft_num": 6, "log_max_ft_size": 20, "max_ft_level": 255, "log_max_flow": 12, "reformat": 0, "decap": 0, "sw_owner": 0, "flow_counter": 1, "push_vlan": 1, "pop_vlan": 1, "push_vlan_2": 1, "pop_vlan_2": 1} {
				if get(p, "flow_table_prop_layout", name) != value {
					t.Fatal(name)
				}
			}
		}
		in[3] = 0
		in[13] = 1
		if firmware(t, m, 0x100, in, 4112)[0] != 3 {
			t.Fatal("reserved input")
		}
		in[13] = 0
		m.embedded = false
		if firmware(t, m, 0x100, in, 4112)[0] != 2 {
			t.Fatal("host exposed eswitch caps")
		}
		m.embedded = true
	}
	caps := m.maximumCaps()
	for _, name := range []string{"eswitch_manager", "vport_group_manager"} {
		if get(caps[:], "cmd_hca_cap", name) != 0 {
			t.Fatal("premature manager advertising")
		}
	}
}

func TestFDBTableCapacityMatchesDiscovery(t *testing.T) {
	m, _ := newTestModel(t)
	m.enabled, m.initialized, m.embedded = true, true, true
	capsIn := make([]byte, 16)
	capsIn[7] = 16
	caps := firmware(t, m, 0x100, capsIn, 4112)
	p := caps[80:144]
	count := 1 << get(p, "flow_table_prop_layout", "log_max_ft_num")
	in := make([]byte, 64)
	in[16] = 4
	set(in[24:], "flow_table_context", "log_size", get(p, "flow_table_prop_layout", "log_max_ft_size"))
	set(in[24:], "flow_table_context", "level", get(p, "flow_table_prop_layout", "max_ft_level")-1)
	ids := make([]uint32, 0, count)
	for i := 0; i < count; i++ {
		ids = append(ids, mustCommand(t, m, 0x930, in))
	}
	if firmware(t, m, 0x930, in, 16)[0] != 0xf {
		t.Fatal("table exhaustion")
	}
	destroy := make([]byte, 64)
	destroy[16] = 4
	binary.BigEndian.PutUint32(destroy[20:], ids[0])
	mustCommand(t, m, 0x931, destroy)
	mustCommand(t, m, 0x930, in)
	// NIC and FDB namespaces have independent budgets and level limits.
	in[16] = 0
	set(in[24:], "flow_table_context", "log_size", 16)
	set(in[24:], "flow_table_context", "level", 127)
	mustCommand(t, m, 0x930, in)
	in[16] = 4
	set(in[24:], "flow_table_context", "log_size", 21)
	if firmware(t, m, 0x930, in, 16)[0] != 3 {
		t.Fatal("oversize table")
	}
	set(in[24:], "flow_table_context", "log_size", 16)
	set(in[24:], "flow_table_context", "level", 255)
	if firmware(t, m, 0x930, in, 16)[0] != 0xf {
		t.Fatal("inclusive terminal level bypassed capacity")
	}
}

func TestStockSlowPathFDBLevel(t *testing.T) {
	m, _, host, wire := managedFixture(t)
	// Captured from stock Ubuntu 6.8 devlink switchdev initialization.
	in, err := hex.DecodeString("09300000000000000000000000000000040000000000000000b80010000000000000000000000000000000000000000000000000000000000000000000000000")
	if err != nil {
		t.Fatal(err)
	}
	table := mustCommand(t, m, 0x930, in)
	groupIn := make([]byte, 1024)
	groupIn[16] = 4
	binary.BigEndian.PutUint32(groupIn[20:], table)
	group := mustCommand(t, m, 0x933, groupIn)
	root := make([]byte, 64)
	root[16] = 4
	binary.BigEndian.PutUint32(root[20:], table)
	mustCommand(t, m, 0x92f, root)
	mustCommand(t, m, 0x936, managedRule(table, group, 0, 4, 0, 0, 4, 0, uplinkVport))
	frame := ethernetFrame()
	host.rx = append(host.rx, bytes.Clone(frame))
	m.ForwardManaged()
	if len(wire.tx) != 1 || !bytes.Equal(wire.tx[0], frame) {
		t.Fatal("high-level FDB forwarding")
	}
	in[16] = 0
	if firmware(t, m, 0x930, in, 16)[0] != 3 {
		t.Fatal("NIC inherited FDB level range")
	}
}
