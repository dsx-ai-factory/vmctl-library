// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func localStateRequest(mod, admin byte, explicit bool) []byte {
	in := make([]byte, 16)
	in[7], in[15] = mod, admin<<4
	if explicit {
		in[8], in[10], in[11] = 0x80, 0xff, 0xfe
	}
	return in
}
func TestLocalESWStateSelectorsAndReset(t *testing.T) {
	m, _, _, _ := managedFixture(t)
	for _, mod := range []byte{1, 2} {
		for _, admin := range []byte{0, 1, 2} {
			in := localStateRequest(mod, admin, mod == 1)
			if out := firmware(t, m, 0x751, in, 16); out[0] != 0 {
				t.Fatal("write", out)
			}
			for _, explicit := range []bool{false, true} {
				if mod == 2 && explicit {
					continue
				}
				out := firmware(t, m, 0x750, localStateRequest(mod, 0, explicit), 16)
				want := admin << 4
				if admin != 0 {
					want |= 1
				}
				if out[0] != 0 || out[15] != want {
					t.Fatal("state", mod, admin, out)
				}
			}
		}
	}
	m.userContexts[7] = true
	in := localStateRequest(2, 0, false)
	in[3] = 7
	if firmware(t, m, 0x750, in, 16)[0] != 0 {
		t.Fatal("DEVX read denied")
	}
	if firmware(t, m, 0x751, in, 16)[0] == 0 {
		t.Fatal("DEVX write accepted")
	}
	for _, bad := range [][]byte{localStateRequest(2, 3, false), localStateRequest(2, 0, true), localStateRequest(1, 3, true)} {
		if firmware(t, m, 0x751, bad, 16)[0] != 3 {
			t.Fatal("invalid state or selector")
		}
	}
	in = localStateRequest(2, 0, false)
	for _, index := range []int{4, 8, 9, 10, 11, 12, 15} {
		bad := bytes.Clone(in)
		bad[index] |= 1
		if firmware(t, m, 0x750, bad, 16)[0] != 3 {
			t.Fatal("reserved field", index)
		}
	}
	m.setHostGate(false)
	if out := firmware(t, m, 0x750, in, 16); out[15] != 0x21 {
		t.Fatal("host grant changed uplink")
	}
	m.port.vportAdmin = 0
	if out := firmware(t, m, 0x750, in, 16); out[15] != 0x21 {
		t.Fatal("manager NIC changed uplink")
	}
	m.port.admin = 2
	if out := firmware(t, m, 0x750, in, 16); out[15] != 0x20 {
		t.Fatal("physical admin ignored")
	}
	m.port.admin = 1
	m.managedUplink = nil
	if out := firmware(t, m, 0x750, in, 16); out[15] != 0x20 {
		t.Fatal("missing attachment up")
	}
	m.Reset()
	if m.port.eswAdmin != 2 || m.port.uplinkAdmin != 2 {
		t.Fatal("reset retained policy")
	}
	m.initialized = true
	m.embedded = false
	if firmware(t, m, 0x750, in, 16)[0] != 3 {
		t.Fatal("host uplink authority")
	}
}

func TestManagerDownPreservesHostUplink(t *testing.T) {
	m, _, host, wire := managedFixture(t)
	mustCommand(t, m, 0x751, localStateRequest(1, 0, true))
	frame := ethernetFrame()
	host.rx = append(host.rx, bytes.Clone(frame))
	wire.rx = append(wire.rx, bytes.Clone(frame))
	m.ForwardManaged()
	if len(host.tx) != 1 || len(wire.tx) != 1 {
		t.Fatal("manager DOWN gated host/uplink")
	}
	table, group := managedTable(t, m, 4, true, false)
	mustCommand(t, m, 0x936, managedRule(table, group, 0, 4, managerVport, 0, 4, 0, hostVport))
	m.forwardManaged(managerVport, 1, frame)
	if len(host.tx) != 1 {
		t.Fatal("DOWN manager injected traffic")
	}
	mustCommand(t, m, 0x751, localStateRequest(1, 2, false))
	m.forwardManaged(managerVport, 1, frame)
	if len(host.tx) != 2 {
		t.Fatal("manager restore failed")
	}
}

func TestUplinkDownPreservesInternalManagerDMA(t *testing.T) {
	m, mem, host, wire := managedFixture(t)
	table, group := managedTable(t, m, 4, true, false)
	mustCommand(t, m, 0x936, managedRule(table, group, 0, 4, managerVport, 0, 4, 0, hostVport))
	mustCommand(t, m, 0x936, managedRule(table, group, 1, 4, hostVport, 0, 4, 0, managerVport))
	mustCommand(t, m, 0x936, managedRule(table, group, 2, 4, uplinkVport, 0, 4, 0, managerVport))
	td := mustCommand(t, m, 0x816, make([]byte, 16))
	in := make([]byte, 272)
	set(in[32:], "tirc", "transport_domain", uint64(td))
	set(in[32:], "tirc", "inline_rqn", 1)
	tir := mustCommand(t, m, 0x900, in)
	nic, ng := managedTable(t, m, 0, true, false)
	mustCommand(t, m, 0x936, managedRule(nic, ng, 0, 0, hostVport, 0, 4, 2, tir))
	wqe := mem.data[0x51000:0x51010]
	binary.BigEndian.PutUint32(wqe, 16384)
	binary.BigEndian.PutUint32(wqe[4:], 0x144)
	binary.BigEndian.PutUint64(wqe[8:], 0x61000)
	binary.BigEndian.PutUint32(mem.data[0x30018:], 1)
	mustCommand(t, m, 0x751, localStateRequest(2, 0, false))
	frame := ethernetFrame()
	wire.rx = append(wire.rx, bytes.Clone(frame))
	m.ForwardManaged()
	if m.cqs[2].producer != 0 || !allZero(mem.data[0x61000:0x61000+len(frame)]) {
		t.Fatal("DOWN uplink delivered to manager")
	}
	// Manager ESW DOWN also blocks host-to-manager receive DMA.
	mustCommand(t, m, 0x751, localStateRequest(1, 0, true))
	host.rx = append(host.rx, bytes.Clone(frame))
	m.ForwardManaged()
	if m.cqs[2].producer != 0 || !allZero(mem.data[0x61000:0x61000+len(frame)]) {
		t.Fatal("DOWN manager received DMA")
	}
	mustCommand(t, m, 0x751, localStateRequest(1, 2, true))
	host.rx = append(host.rx, bytes.Clone(frame))
	m.ForwardManaged()
	m.forwardManaged(managerVport, 1, frame)
	if m.cqs[2].producer != 1 || !bytes.Equal(mem.data[0x61000:0x61000+len(frame)], frame) || len(host.tx) != 1 || len(wire.tx) != 0 {
		t.Fatal("uplink DOWN disrupted internal path")
	}
	rule := managedRule(table, group, 0, 4, managerVport, 0, 4, 0, uplinkVport)
	rule[7] = 1
	mustCommand(t, m, 0x936, rule)
	m.forwardManaged(managerVport, 1, frame)
	if len(wire.tx) != 0 {
		t.Fatal("manager injected into DOWN uplink")
	}
	mustCommand(t, m, 0x751, localStateRequest(2, 2, false))
	m.forwardManaged(managerVport, 1, frame)
	if len(wire.tx) != 1 {
		t.Fatal("uplink restore failed")
	}
}
