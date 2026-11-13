// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: Apache-2.0
package model

import (
	"encoding/binary"
	"testing"
)

func TestPlaneIdentityAndReset(t *testing.T) {
	for plane := uint8(0); plane < 4; plane++ {
		m, _ := newTestModel(t)
		if !m.connectX9 && plane > 1 {
			continue
		}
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
		invalid := uint8(2)
		if m.connectX9 {
			invalid = 4
		}
		if err := m.ConfigurePlane(invalid); err == nil {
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

// CX9 exposes one physical switch identity across its planes while each plane
// retains its own VHCA owner and forwarding resources.
func TestPlaneSwitchDomainIdentity(t *testing.T) {
	const board = uint64(0x020000095001)
	var switches [4]uint64
	var cx9 bool
	for plane := uint8(0); plane < 4; plane++ {
		m, _ := newTestModel(t)
		if !m.connectX9 && plane > 1 {
			continue
		}
		if err := m.ConfigurePlane(plane); err != nil {
			t.Fatal(err)
		}
		m.ConfigureFunction(true, true, board, nil)
		m.ConfigureESwitchManager(true)
		if err := m.ConfigureHostMAC([6]byte{2, 0, 0, 9, 0x50, 1}); err != nil {
			t.Fatal(err)
		}
		if err := m.DeclareSFs(); err != nil {
			t.Fatal(err)
		}
		m.enabled, m.initialized = true, true
		local := firmware(t, m, 0x754, make([]byte, 16), 272)
		if local[0] != 0 {
			t.Fatalf("local query: %x", local)
		}
		switches[plane] = get(local[16:], "nic_vport_context", "system_image_guid")
		cx9 = m.connectX9
		if cx9 && switches[plane] != board {
			t.Fatal("CX9 plane is outside the physical switch group")
		}
		if get(local[16:], "nic_vport_context", "node_guid") != board {
			t.Fatal("board identity changed")
		}
		remote := make([]byte, 16)
		remote[8] = 0x80
		out := firmware(t, m, 0x754, remote, 272)
		if out[0] != 0 || get(out[16:], "nic_vport_context", "system_image_guid") != switches[plane] {
			t.Fatal("unbooted host is outside its switch domain")
		}
		mustCommand(t, m, 0x113, sfRequest(SFBaseID, 16))
		child := m.sfs[0].model
		if get(child.port.context[:], "nic_vport_context", "system_image_guid") != switches[plane] {
			t.Fatal("SF is outside its parent switch domain")
		}
		host, _ := newTestModel(t)
		if err := host.ConfigurePlane(plane); err != nil {
			t.Fatal(err)
		}
		host.ConfigureFunction(false, true, board, nil)
		if get(host.port.context[:], "nic_vport_context", "system_image_guid") != switches[plane] {
			t.Fatal("host and manager disagree on switch domain")
		}
		identityIn, identityOut := make([]byte, 284), make([]byte, 284)
		binary.BigEndian.PutUint32(identityIn[16:], 64)
		binary.BigEndian.PutUint32(identityIn[20:], 2) // NV_BASE_MAC_GUID
		if !m.fixedIdentityRegister(0x9024, false, identityIn, identityOut) || identityOut[0] != 0 || binary.BigEndian.Uint64(identityOut[36:44]) != board {
			t.Fatal("switch domain leaked into board firmware inventory")
		}
		m.Reset()
		if get(m.port.context[:], "nic_vport_context", "system_image_guid") != switches[plane] || m.deviceGUID != board {
			t.Fatal("reset changed switch or board identity")
		}
	}
	for i, id := range switches {
		if id == 0 {
			continue
		}
		for j := 0; j < i; j++ {
			if !cx9 && id == switches[j] {
				t.Fatal("independent FDB planes advertise the same switch domain")
			}
		}
	}
}

func TestPlaneHWSDestinationOwnerIsolation(t *testing.T) {
	for plane := uint8(0); plane < 4; plane++ {
		m, _ := newTestModel(t)
		if !m.connectX9 && plane > 1 {
			continue
		}
		if err := m.ConfigurePlane(plane); err != nil {
			t.Fatal(err)
		}
		m.ConfigureFunction(true, true, 0x020000095001, nil)
		local := uint16(get(m.caps[:], "cmd_hca_cap", "vhca_id"))
		param := make([]byte, 16)
		param[4] = 0x80
		for owner := uint16(2); owner <= 8; owner += 2 {
			binary.BigEndian.PutUint16(param[:2], owner)
			if got := m.validSTCDestination(0x86, param); got != (owner == local) {
				t.Fatalf("plane %d owner %d: accepted=%v", plane, owner, got)
			}
		}
	}
}
