// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/functioncontrol"
	"math/bits"
	"testing"
)

func policyRequest(admin byte) []byte {
	in := make([]byte, 16)
	in[7] = 1
	in[8] = 0x80
	in[15] = admin << 4
	return in
}
func TestRemoteAdminPolicyRoutingAndInventory(t *testing.T) {
	m, _, host, wire := managedFixture(t)
	published := byte(9)
	m.SetHostAdminPublisher(func(v byte) { published = v })
	m.SetRemoteVport(functioncontrol.VportSnapshot{Admin: 2, Up: true}, true)
	frame := ethernetFrame()
	for _, admin := range []byte{0, 1, 2, 0} {
		mustCommand(t, m, 0x751, policyRequest(admin))
		if published != admin {
			t.Fatal("policy not published")
		}
		before := len(wire.tx)
		host.rx = append(host.rx, frame)
		m.ForwardManaged()
		want := before
		if admin != 0 {
			want++
		}
		if len(wire.tx) != want {
			t.Fatal("legacy policy admission", admin)
		}
		out := firmware(t, m, 0x750, policyRequest(0), 16)
		wantState := admin << 4
		if admin != 0 {
			wantState |= 1
		}
		if out[0] != 0 || out[15] != wantState {
			t.Fatal("eswitch state", out)
		}
		inventory := firmware(t, m, 0x740, make([]byte, 16), 128)
		if inventory[17] != 0 || !m.hostEnabled {
			t.Fatal("vport policy revoked HCA grant")
		}
	}
	table, group := managedTable(t, m, 4, true, false)
	mustCommand(t, m, 0x936, managedRule(table, group, 0, 4, hostVport, 0, 4, 0, uplinkVport))
	before := len(wire.tx)
	host.rx = append(host.rx, frame)
	m.ForwardManaged()
	if len(wire.tx) != before {
		t.Fatal("FDB bypassed policy")
	}
	mustCommand(t, m, 0x751, policyRequest(2))
	host.rx = append(host.rx, frame)
	m.ForwardManaged()
	if len(wire.tx) != before+1 {
		t.Fatal("FDB failed to restore")
	}
	mustCommand(t, m, 0x751, policyRequest(0))
	m.setHostGate(false)
	m.setHostGate(true)
	if m.remoteAdmin != 0 || published != 0 {
		t.Fatal("HCA grant reset policy")
	}
	m.Reset()
	if m.remoteAdmin != 2 || published != 2 || m.hostEnabled {
		t.Fatal("reset policy/gate")
	}
}
func TestHostAppliesAdminWithoutChangingHCAReadiness(t *testing.T) {
	m, _ := newTestModel(t)
	m.ConfigureFunction(false, true, 9, nil)
	link := &gateLink{}
	m.SetPacketLink(link)
	if err := m.SetHostControl(true, 2); err != nil {
		t.Fatal(err)
	}
	if !m.link.TryTransmit([]byte{1}) || !m.linkUp() {
		t.Fatal("initial grant")
	}
	if err := m.SetHostControl(true, 0); err != nil {
		t.Fatal(err)
	}
	if !m.functionAvailable() || m.linkUp() || m.link.TryTransmit([]byte{1}) {
		t.Fatal("HCA/carrier/transport separation")
	}
	if _, ok := m.link.TryReceive(); ok {
		t.Fatal("RX during policy DOWN")
	}
	if bits.ReverseBytes32(uint32(m.Read(0x1fc, 4)))&(1<<31) != 0 {
		t.Fatal("policy DOWN reported HCA unavailable")
	}
	m.resetResources()
	if m.hostAdmin != 0 || m.link.TryTransmit([]byte{1}) {
		t.Fatal("host resource reset bypassed policy")
	}
	for _, admin := range []byte{1, 2} {
		if err := m.SetHostControl(true, admin); err != nil {
			t.Fatal(err)
		}
		if !m.linkUp() || !m.link.TryTransmit([]byte{1}) {
			t.Fatal("policy restore")
		}
	}
	if err := m.SetHostControl(false, 1); err != nil {
		t.Fatal(err)
	}
	if m.link.TryTransmit([]byte{1}) {
		t.Fatal("UP bypassed HCA revoke")
	}
}
func TestRemoteAdminRejectsForeignAndMalformedWrites(t *testing.T) {
	m, _, _, _ := managedFixture(t)
	m.userContexts[7] = true
	cases := [][]byte{policyRequest(3), policyRequest(0), policyRequest(0), policyRequest(0), policyRequest(0)}
	cases[1][3] = 7
	cases[2][11] = 1
	cases[3][15] = 1
	cases[4][7] = 0
	for _, in := range cases {
		if out := firmware(t, m, 0x751, in, 16); out[0] == 0 || m.remoteAdmin != 2 {
			t.Fatal("invalid policy accepted", in, out)
		}
	}
	read := policyRequest(0)
	binary.BigEndian.PutUint16(read[2:], 7)
	if out := firmware(t, m, 0x750, read, 16); out[0] != 0 || out[15] != 0x20 {
		t.Fatal("policy read without host observation")
	}
	m.embedded = false
	if firmware(t, m, 0x751, policyRequest(0), 16)[0] == 0 {
		t.Fatal("host acquired remote authority")
	}
}

func TestHostDownPreservesManagerUplinkPath(t *testing.T) {
	testHostGatePreservesManagerUplink(t, func(m *Model) { mustCommand(t, m, 0x751, policyRequest(0)) })
}

func TestHostHCADisabledPreservesManagerUplinkPath(t *testing.T) {
	testHostGatePreservesManagerUplink(t, func(m *Model) { m.setHostGate(false) })
}

func testHostGatePreservesManagerUplink(t *testing.T, disable func(*Model)) {
	t.Helper()
	m, mem, host, wire := managedFixture(t)
	table, group := managedTable(t, m, 4, true, false)
	mustCommand(t, m, 0x936, managedRule(table, group, 0, 4, managerVport, 0, 4, 0, uplinkVport))
	mustCommand(t, m, 0x936, managedRule(table, group, 1, 4, uplinkVport, 0, 4, 0, managerVport))
	td := mustCommand(t, m, 0x816, make([]byte, 16))
	in := make([]byte, 272)
	set(in[32:], "tirc", "transport_domain", uint64(td))
	set(in[32:], "tirc", "inline_rqn", 1)
	tir := mustCommand(t, m, 0x900, in)
	nic, ng := managedTable(t, m, 0, true, false)
	mustCommand(t, m, 0x936, managedRule(nic, ng, 0, 0, uplinkVport, 0, 4, 2, tir))
	wqe := mem.data[0x51000:0x51010]
	binary.BigEndian.PutUint32(wqe, 16384)
	binary.BigEndian.PutUint32(wqe[4:], 0x144)
	binary.BigEndian.PutUint64(wqe[8:], 0x61000)
	binary.BigEndian.PutUint32(mem.data[0x30018:], 1)
	disable(m)
	frame := ethernetFrame()
	wire.rx = append(wire.rx, frame)
	m.ForwardManaged()
	m.forwardManaged(managerVport, 1, frame)
	if len(wire.tx) != 1 || m.cqs[2].producer != 1 || len(host.tx) != 0 {
		t.Fatal("host DOWN disrupted manager/uplink or leaked to host")
	}
	// An explicit manager-to-host rule remains blocked.
	rule := managedRule(table, group, 0, 4, managerVport, 0, 4, 0, hostVport)
	rule[7] = 1
	mustCommand(t, m, 0x936, rule)
	m.forwardManaged(managerVport, 1, frame)
	if len(host.tx) != 0 {
		t.Fatal("manager injected into DOWN host")
	}
}
