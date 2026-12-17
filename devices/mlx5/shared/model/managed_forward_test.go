// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func managedFixture(t *testing.T) (*Model, *memory, *testLink, *testLink) {
	m, mem, _ := packetFixture(t)
	m.embedded = true
	m.setHostGate(true)
	host, wire := &testLink{}, &testLink{}
	m.SetManagedLinks(host, wire)
	return m, mem, host, wire
}
func managedTable(t *testing.T, m *Model, kind byte, sourceMask, sqnMask bool) (uint32, uint32) {
	in := make([]byte, 64)
	in[16] = kind
	in[27] = 3
	table := mustCommand(t, m, 0x930, in)
	in = make([]byte, 1024)
	in[16] = kind
	binary.BigEndian.PutUint32(in[20:], table)
	binary.BigEndian.PutUint32(in[36:], 7)
	if sourceMask || sqnMask {
		in[63] = 2
	}
	mask := section(in, "create_flow_group_in", "match_criteria")
	if sourceMask {
		set(mask[64:], "fte_match_set_misc", "source_port", 0xffff)
	}
	if sqnMask {
		set(mask[64:], "fte_match_set_misc", "source_sqn", 0xffffff)
	}
	group := mustCommand(t, m, 0x933, in)
	root := make([]byte, 64)
	root[16] = kind
	binary.BigEndian.PutUint32(root[20:], table)
	mustCommand(t, m, 0x92f, root)
	return table, group
}
func managedRule(table, group, index uint32, kind byte, source uint16, sqn uint32, action uint64, destKind byte, dest uint32) []byte {
	size := 832
	if action == 4 {
		size += 8
	}
	in := make([]byte, size)
	in[16] = kind
	binary.BigEndian.PutUint32(in[20:], table)
	binary.BigEndian.PutUint32(in[32:], index)
	ctx := in[64:]
	set(ctx, "flow_context", "group_id", uint64(group))
	set(ctx, "flow_context", "action", action)
	match := section(ctx, "flow_context", "match_value")
	set(match[64:], "fte_match_set_misc", "source_port", uint64(source))
	set(match[64:], "fte_match_set_misc", "source_sqn", uint64(sqn))
	if action == 4 {
		set(ctx, "flow_context", "destination_list_size", 1)
		binary.BigEndian.PutUint32(in[832:], uint32(destKind)<<24|dest)
	}
	return in
}
func TestManagedFDBAllowDropRestoreAndGate(t *testing.T) {
	m, _, host, wire := managedFixture(t)
	frame := ethernetFrame()
	host.rx = append(host.rx, bytes.Clone(frame))
	wire.rx = append(wire.rx, bytes.Clone(frame))
	m.ForwardManaged()
	if len(host.tx) != 1 || len(wire.tx) != 1 {
		t.Fatal("legacy path failed")
	}
	table, group := managedTable(t, m, 4, true, false)
	host.rx = append(host.rx, bytes.Clone(frame))
	m.ForwardManaged()
	if len(wire.tx) != 1 {
		t.Fatal("FDB miss fell back to legacy forwarding")
	}
	rule := managedRule(table, group, 0, 4, hostVport, 0, 4, 0, uplinkVport)
	mustCommand(t, m, 0x936, rule)
	mustCommand(t, m, 0x936, managedRule(table, group, 1, 4, uplinkVport, 0, 4, 0, hostVport))
	host.rx = append(host.rx, bytes.Clone(frame))
	wire.rx = append(wire.rx, bytes.Clone(frame))
	m.ForwardManaged()
	if len(host.tx) != 2 || len(wire.tx) != 2 || !bytes.Equal(wire.tx[1], frame) {
		t.Fatal("FDB destination routing")
	}
	drop := managedRule(table, group, 0, 4, hostVport, 0, 2, 0, 0)
	drop[7] = 1
	mustCommand(t, m, 0x936, drop)
	host.rx = append(host.rx, bytes.Clone(frame))
	m.ForwardManaged()
	if len(wire.tx) != 2 {
		t.Fatal("DROP forwarded")
	}
	rule[7] = 1
	mustCommand(t, m, 0x936, rule)
	host.rx = append(host.rx, bytes.Clone(frame))
	m.ForwardManaged()
	if len(wire.tx) != 3 {
		t.Fatal("restore failed")
	}
	m.setHostGate(false)
	host.rx = append(host.rx, bytes.Clone(frame))
	wire.rx = append(wire.rx, bytes.Clone(frame))
	m.ForwardManaged()
	if len(wire.tx) != 3 || len(host.tx) != 2 || len(host.rx) != 0 || len(wire.rx) != 0 {
		t.Fatal("revocation did not drain/drop")
	}
	m.setHostGate(true)
	m.ForwardManaged()
	if len(wire.tx) != 3 {
		t.Fatal("replayed revoked frame")
	}
	m.Reset()
	if m.fdbRoot != 0 || len(m.tables) != 0 {
		t.Fatal("reset retained FDB")
	}
}
func TestManagedFDBAuthorityAndDestinationValidation(t *testing.T) {
	m, _, _, _ := managedFixture(t)
	in := make([]byte, 64)
	in[16] = 4
	m.embedded = false
	if firmware(t, m, 0x930, in, 16)[0] != 3 {
		t.Fatal("host owns FDB")
	}
	m.embedded = true
	m.userContexts[7] = true
	in[3] = 7
	if firmware(t, m, 0x930, in, 16)[0] != 3 {
		t.Fatal("userspace acquired kernel FDB")
	}
	table, group := managedTable(t, m, 4, true, false)
	for _, dest := range []uint32{1, 0xfffd, 0x10000} {
		if firmware(t, m, 0x936, managedRule(table, group, 0, 4, 0, 0, 4, 0, dest), 16)[0] != 3 {
			t.Fatal("phantom vport", dest)
		}
	}
	// NIC RX cannot gain a vport destination just because its owner is ECPF.
	nt, ng := managedTable(t, m, 0, false, false)
	if firmware(t, m, 0x936, managedRule(nt, ng, 0, 0, 0, 0, 4, 0, uplinkVport), 16)[0] != 3 {
		t.Fatal("NIC RX escaped into FDB")
	}
	m.fdbRoot = 0xffffff
	_, _, _, wire := managedFixture(t)
	m.managedUplink = wire
	m.forwardManaged(hostVport, 0, ethernetFrame())
	if len(wire.tx) != 0 {
		t.Fatal("missing FDB root failed open")
	}
}
func TestManagedFDBRepresentorReceiveUsesManagerDMA(t *testing.T) {
	m, mem, host, wire := managedFixture(t)
	fdb, fg := managedTable(t, m, 4, true, false)
	mustCommand(t, m, 0x936, managedRule(fdb, fg, 0, 4, hostVport, 0, 4, 0, managerVport))
	td := mustCommand(t, m, 0x816, make([]byte, 16))
	in := make([]byte, 272)
	set(in[32:], "tirc", "transport_domain", uint64(td))
	set(in[32:], "tirc", "inline_rqn", 1)
	tir := mustCommand(t, m, 0x900, in)
	nic, ng := managedTable(t, m, 0, true, false)
	mustCommand(t, m, 0x936, managedRule(nic, ng, 0, 0, hostVport, 0, 4, 2, tir))
	frame := ethernetFrame()
	wqe := mem.data[0x51000:0x51010]
	binary.BigEndian.PutUint32(wqe, 16384)
	binary.BigEndian.PutUint32(wqe[4:], 0x144)
	binary.BigEndian.PutUint64(wqe[8:], 0x61000)
	binary.BigEndian.PutUint32(mem.data[0x30018:], 1)
	host.rx = append(host.rx, bytes.Clone(frame))
	m.ForwardManaged()
	if m.cqs[2].producer != 1 || !bytes.Equal(mem.data[0x61000:0x61000+len(frame)], frame) || len(wire.tx) != 0 {
		t.Fatal("representor DMA/completion")
	}
	host.rx = append(host.rx, bytes.Clone(frame))
	m.ForwardManaged()
	if m.cqs[2].producer != 1 {
		t.Fatal("unposted receive overwritten")
	}
}
func TestManagedFDBManagerSQIdentityAndCompletion(t *testing.T) {
	for _, drop := range []bool{false, true} {
		t.Run(map[bool]string{false: "forward", true: "drop"}[drop], func(t *testing.T) {
			m, mem, host, wire := managedFixture(t)
			table, group := managedTable(t, m, 4, true, true)
			action := uint64(4)
			if drop {
				action = 2
			}
			mustCommand(t, m, 0x936, managedRule(table, group, 0, 4, managerVport, 1, action, 0, hostVport))
			frame := ethernetFrame()
			copy(mem.data[0x60000:], frame)
			wqe := mem.data[0x50000:0x50040]
			wqe[3] = 0xa
			wqe[11] = 8
			binary.BigEndian.PutUint32(wqe[4:], 1<<8|3)
			binary.BigEndian.PutUint32(wqe[32:], uint32(len(frame)))
			binary.BigEndian.PutUint32(wqe[36:], 0x144)
			binary.BigEndian.PutUint64(wqe[40:], 0x60000)
			binary.BigEndian.PutUint32(mem.data[0x30014:], 1)
			ringSend(t, m, 1)
			if err := m.HandleEvents(); err != nil {
				t.Fatal(err)
			}
			want := 1
			if drop {
				want = 0
			}
			if len(host.tx) != want || len(wire.tx) != 0 || m.cqs[1].producer != 1 {
				t.Fatal("SQ source routing/completion")
			}
			m.forwardManaged(managerVport, 2, frame)
			if len(host.tx) != want {
				t.Fatal("wrong SQ inherited representor rule")
			}
		})
	}
}
func TestManagedForwardBoundedDrainAndCongestion(t *testing.T) {
	m, _, host, wire := managedFixture(t)
	wire.blocked = true
	for range 300 {
		host.rx = append(host.rx, ethernetFrame())
	}
	m.ForwardManaged()
	if len(host.rx) != 44 || len(wire.tx) != 0 {
		t.Fatal("unbounded drain or congestion retention")
	}
	wire.blocked = false
	m.ForwardManaged()
	if len(wire.tx) != 44 {
		t.Fatal("dropped packets replayed")
	}
}
