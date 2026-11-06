// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: Apache-2.0
package model

import "testing"

func TestPlaneIdentityAndReset(t *testing.T) {
	for plane := uint8(0); plane < 2; plane++ {
		m, _ := newTestModel(t)
		if err := m.ConfigurePlane(plane); err != nil {
			t.Fatal(err)
		}
		m.ConfigureFunction(true, true, 0x020000095001, nil)
		caps := m.maximumCaps()
		if get(caps[:], "cmd_hca_cap", "vhca_id") != 2+2*uint64(plane) || get(caps[:], "cmd_hca_cap", "native_port_num") != uint64(plane)+1 || get(caps[:], "cmd_hca_cap", "num_ports") != 1 {
			t.Fatal("wrong local identity")
		}
		m.enabled = true
		in := make([]byte, 16)
		in[8] = 0x80
		out := firmware(t, m, 0x100, in, 4112)
		if out[0] != 0 || get(out[16:], "cmd_hca_cap", "vhca_id") != 1+2*uint64(plane) {
			t.Fatal("wrong remote slot")
		}
		m.enabled = true
		if err := m.ConfigurePlane(1 - plane); err == nil {
			t.Fatal("live identity changed")
		}
		m.Reset()
		if m.plane != plane || m.deviceGUID != 0x020000095001 {
			t.Fatal("reset changed physical identity")
		}
		if err := m.ConfigurePlane(2); err == nil {
			t.Fatal("invalid plane accepted")
		}
	}
}

func TestPlaneFDBOwnerIsolation(t *testing.T) {
	m, _, _, wire := managedFixture(t)
	m.enabled = false
	if err := m.ConfigurePlane(1); err != nil {
		t.Fatal(err)
	}
	m.enabled = true
	table, group := managedTable(t, m, 4, true, true)
	rule := managedRule(table, group, 0, 4, managerVport, 17, 4, 0, uplinkVport)
	copy(rule[832:], []byte{0, 0, 0xff, 0xff, 0x80, 0, 0, 2})
	if firmware(t, m, 0x936, rule, 16)[0] != 3 {
		t.Fatal("other plane owner accepted")
	}
	rule[839] = 4
	mustCommand(t, m, 0x936, rule)
	m.forwardManaged(managerVport, 17, ethernetFrame())
	if len(wire.tx) != 1 {
		t.Fatal("local plane owner did not forward")
	}
}
