//go:build !connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/functioncontrol"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/mpesw"
	"testing"
)

// Each link holds detached peer target metadata and copied queued packets.
// Packet execution is explicitly pumped on the receiver, never a sender callback.
type modelMultiportLink struct {
	session  [2]uint64
	targets  map[multiportTargetKey]uint64
	outgoing []mpesw.Packet
	full     bool
}

func (l *modelMultiportLink) MultiportSession() (uint64, uint64) { return l.session[0], l.session[1] }
func (l *modelMultiportLink) MultiportTarget(deliver bool, id uint32) uint64 {
	return l.targets[multiportTargetKey{deliver, id}]
}
func (l *modelMultiportLink) SendMultiport(p mpesw.Packet) bool {
	if l.full {
		return false
	}
	p.Frame = bytes.Clone(p.Frame)
	l.outgoing = append(l.outgoing, p)
	return true
}
func (l *modelMultiportLink) snapshot(targets []MultiportTarget) {
	l.targets = make(map[multiportTargetKey]uint64)
	for _, p := range targets {
		l.targets[multiportTargetKey{p.Deliver, p.ID}] = p.Lease
	}
}
func (l *modelMultiportLink) drain(receiver *Model) {
	packets := l.outgoing
	l.outgoing = nil
	for _, p := range packets {
		receiver.ReceiveMultiport(p)
	}
}

type multiportFixture struct {
	m          [2]*Model
	mem        [2]*memory
	host, wire [2]*testLink
	link       [2]*modelMultiportLink
}

func forwardingPair(t *testing.T) *multiportFixture {
	t.Helper()
	p := &multiportFixture{}
	for i := range 2 {
		m, mem, host, wire := managedFixture(t)
		m.enabled, m.initialized = false, false
		if err := m.ConfigurePlane(uint8(i)); err != nil {
			t.Fatal(err)
		}
		m.ConfigureFunction(true, true, 0x020000041001, nil)
		m.ConfigureESwitchManager(true)
		if !m.eswitchManager {
			t.Fatal("configured manager has no eswitch authority")
		}
		if err := m.ConfigureVFCapacity(2); err != nil {
			t.Fatal(err)
		}
		link := &modelMultiportLink{session: [2]uint64{uint64(100 + i), uint64(101 - i)}}
		if err := m.ConfigureMultiportForwarding(link); err != nil {
			t.Fatal(err)
		}
		m.enabled, m.initialized = true, true
		m.setHostGate(true)
		if status := m.SetMultiportForwarding(true); status != 0 {
			t.Fatal(status)
		}
		p.m[i], p.mem[i], p.host[i], p.wire[i], p.link[i] = m, mem, host, wire, link
	}
	if p.mem[0] == p.mem[1] || &p.mem[0].data[0] == &p.mem[1].data[0] {
		t.Fatal("memory fixtures alias")
	}
	p.refresh()
	return p
}
func (p *multiportFixture) refresh() {
	p.link[0].snapshot(p.m[1].MultiportTargets())
	p.link[1].snapshot(p.m[0].MultiportTargets())
}
func foreignRule(table, group, index uint32, source uint16, kind byte, dest uint32, owner uint16) []byte {
	in := managedRule(table, group, index, 4, source, 0, 4, kind, dest)
	in[836] = 0x80
	binary.BigEndian.PutUint16(in[838:], owner)
	return in
}
func foreignRoot(t *testing.T, m *Model, table uint32, owner uint16) {
	t.Helper()
	in := make([]byte, 64)
	in[16], in[28] = 4, 0x80
	binary.BigEndian.PutUint32(in[20:], table)
	binary.BigEndian.PutUint16(in[30:], owner)
	mustCommand(t, m, 0x92f, in)
}
func TestMultiportForeignVFDestinationHonorsOwnerPolicy(t *testing.T) {
	p := forwardingPair(t)
	m := p.m[1]
	vf := &testLink{}
	if err := m.SetRemoteVFInventory(2, 1); err != nil {
		t.Fatal(err)
	}
	if err := m.SetRemoteVF(1, functioncontrol.VportSnapshot{Nonce: 77, Admin: 2, Up: true}, true, vf); err != nil {
		t.Fatal(err)
	}
	table, group := managedTable(t, p.m[0], 4, true, false)
	p.refresh()
	mustCommand(t, p.m[0], 0x936, foreignRule(table, group, 0, uplinkVport, 0, 1, 4))
	before := bytes.Clone(p.mem[0].data)
	p.m[0].forwardManaged(uplinkVport, 0, ethernetFrame())
	if len(vf.tx) != 0 || len(p.link[0].outgoing) != 1 {
		t.Fatal("sender executed foreign output")
	}
	p.link[0].drain(m)
	if len(vf.tx) != 1 || !bytes.Equal(vf.tx[0], ethernetFrame()) || !bytes.Equal(before, p.mem[0].data) {
		t.Fatal("foreign VF output or sender memory changed")
	}
	for _, gate := range []string{"host", "admin", "down", "absent"} {
		m.hostEnabled = true
		m.vfVports[1].admin = 2
		m.vfVports[1].present = true
		m.vfVports[1].snapshot.Up = true
		p.m[0].forwardManaged(uplinkVport, 0, ethernetFrame())
		switch gate {
		case "host":
			m.hostEnabled = false
		case "admin":
			m.vfVports[1].admin = 0
		case "down":
			m.vfVports[1].snapshot.Up = false
		case "absent":
			m.vfVports[1].present = false
		}
		p.link[0].drain(m)
		if len(vf.tx) != 1 {
			t.Fatalf("owner %s gate bypassed", gate)
		}
	}
}
func TestMultiportSharedRootUsesReceiverDMAAndIngressOnce(t *testing.T) {
	p := forwardingPair(t)
	master, slave := p.m[0], p.m[1]
	// The owner's own host ACL drops. Foreign input has already passed its
	// source owner's ingress ACL, so this ACL must never run for that packet.
	acl, ag := ingressTable(t, master, hostVport)
	mustCommand(t, master, 0x936, ingressRule(acl, ag, hostVport, 2, 0))
	fdb, fg := managedTable(t, master, 4, true, false)
	mustCommand(t, master, 0x936, managedRule(fdb, fg, 0, 4, hostVport, 0, 4, 0, managerVport))
	td := mustCommand(t, master, 0x816, make([]byte, 16))
	in := make([]byte, 272)
	set(in[32:], "tirc", "transport_domain", uint64(td))
	set(in[32:], "tirc", "inline_rqn", 1)
	tir := mustCommand(t, master, 0x900, in)
	nic, ng := managedTable(t, master, 0, true, false)
	mustCommand(t, master, 0x936, managedRule(nic, ng, 0, 0, hostVport, 0, 4, 2, tir))
	wqe := p.mem[0].data[0x51000:0x51010]
	binary.BigEndian.PutUint32(wqe, 16384)
	binary.BigEndian.PutUint32(wqe[4:], 0x144)
	binary.BigEndian.PutUint64(wqe[8:], 0x61000)
	binary.BigEndian.PutUint32(p.mem[0].data[0x30018:], 1)
	p.refresh()
	foreignRoot(t, slave, fdb, 2)
	before := bytes.Clone(p.mem[1].data)
	slave.forwardManaged(hostVport, 0, ethernetFrame())
	if len(p.link[1].outgoing) != 1 || master.cqs[2].producer != 0 {
		t.Fatal("sender ran receiver DMA")
	}
	p.link[1].drain(master)
	if master.cqs[2].producer != 1 || !bytes.Equal(p.mem[0].data[0x61000:0x61000+60], ethernetFrame()) || !bytes.Equal(before, p.mem[1].data) {
		t.Fatal("shared-root DMA/completion ownership")
	}
	// Source owner's DROP must stop the packet before it enters the peer channel.
	acl, ag = ingressTable(t, slave, hostVport)
	mustCommand(t, slave, 0x936, ingressRule(acl, ag, hostVport, 2, 0))
	slave.forwardManaged(hostVport, 0, ethernetFrame())
	if len(p.link[1].outgoing) != 0 {
		t.Fatal("source ingress DROP bypassed")
	}
}
func TestMultiportLeaseSessionAndTraversalBounds(t *testing.T) {
	p := forwardingPair(t)
	table, group := managedTable(t, p.m[0], 4, true, false)
	p.refresh()
	mustCommand(t, p.m[0], 0x936, foreignRule(table, group, 0, hostVport, 0, uplinkVport, 4))
	p.m[0].forwardManaged(hostVport, 0, ethernetFrame())
	stale := p.link[0].outgoing[0]
	p.link[0].outgoing = nil
	p.m[1].SetMultiportForwarding(false)
	p.m[1].SetMultiportForwarding(true)
	p.m[1].ReceiveMultiport(stale)
	if len(p.wire[1].tx) != 0 {
		t.Fatal("old target lease survived mode transition")
	}
	p.refresh()
	p.m[0].forwardManaged(hostVport, 0, ethernetFrame())
	if len(p.link[0].outgoing) != 0 {
		t.Fatal("stale rule rebound to a new target lease")
	}
	// A newly programmed destination binds the new lease.
	rule := foreignRule(table, group, 0, hostVport, 0, uplinkVport, 4)
	rule[7] = 1
	mustCommand(t, p.m[0], 0x936, rule)
	p.link[0].session = [2]uint64{500, 501}
	p.m[0].forwardManaged(hostVport, 0, ethernetFrame())
	if len(p.link[0].outgoing) != 0 {
		t.Fatal("session change retained forwarding admission")
	}
	p.m[0].SetMultiportForwarding(true)
	p.m[0].forwardManaged(hostVport, 0, ethernetFrame())
	if len(p.link[0].outgoing) != 0 {
		t.Fatal("old rule survived explicit new activation")
	}
	// A cross-owner table cycle consumes the shared budget; it cannot reset
	// the traversal count at each receiver or fall back to legacy forwarding.
	p = forwardingPair(t)
	a, ag := managedTable(t, p.m[0], 4, true, false)
	b, bg := managedTable(t, p.m[1], 4, true, false)
	p.refresh()
	mustCommand(t, p.m[0], 0x936, foreignRule(a, ag, 0, hostVport, 1, b, 4))
	mustCommand(t, p.m[1], 0x936, foreignRule(b, bg, 0, hostVport, 1, a, 2))
	p.m[0].forwardManaged(hostVport, 0, ethernetFrame())
	for i := 0; i < 12; i++ {
		p.link[0].drain(p.m[1])
		p.link[1].drain(p.m[0])
	}
	if len(p.link[0].outgoing)+len(p.link[1].outgoing) != 0 || len(p.wire[0].tx)+len(p.wire[1].tx) != 0 {
		t.Fatal("unbounded cross-owner cycle or legacy escape")
	}
	// Independently bound table work even with remaining hop headroom.
	lease := p.m[1].localMultiportTarget(false, b)
	p.m[1].ReceiveMultiport(mpesw.Packet{SourceOwner: 2, Table: b, Vport: hostVport, SourceVport: hostVport, Hops: 1, Budget: 1, TargetLease: lease, Frame: ethernetFrame()})
	if len(p.link[1].outgoing) != 0 {
		t.Fatal("table visit budget reset at receiver")
	}
}
func TestMultiportWrongOwnerAndUnknownTargetRejected(t *testing.T) {
	p := forwardingPair(t)
	table, group := managedTable(t, p.m[0], 4, true, false)
	p.refresh()
	for _, owner := range []uint16{1, 6, 0xffff} {
		if firmware(t, p.m[0], 0x936, foreignRule(table, group, 0, hostVport, 0, uplinkVport, owner), 16)[0] != 3 {
			t.Fatal("foreign board owner admitted")
		}
	}
	if firmware(t, p.m[0], 0x936, foreignRule(table, group, 0, hostVport, 0, 42, 4), 16)[0] != 3 {
		t.Fatal("unknown remote vport admitted")
	}
	p.m[0].SetMultiportForwarding(false)
	if firmware(t, p.m[0], 0x936, foreignRule(table, group, 0, hostVport, 0, uplinkVport, 4), 16)[0] != 3 {
		t.Fatal("disabled shared mode admitted foreign owner")
	}
}

func TestMultiportReusedTableIDRejectsQueuedOldLease(t *testing.T) {
	p := forwardingPair(t)
	master, slave := p.m[0], p.m[1]
	table, group := managedTable(t, master, 4, true, false)
	p.refresh()
	foreignRoot(t, slave, table, 2)
	slave.forwardManaged(hostVport, 0, ethernetFrame())
	if len(p.link[1].outgoing) != 1 {
		t.Fatal("missing queued continuation")
	}
	// Destroy and replace the exact target through real firmware commands.
	in := make([]byte, 64)
	in[16] = 4
	binary.BigEndian.PutUint32(in[20:], table)
	binary.BigEndian.PutUint32(in[24:], group)
	mustCommand(t, master, 0x934, in)
	in = make([]byte, 64)
	in[16], in[7] = 4, 1
	mustCommand(t, master, 0x92f, in)
	in = make([]byte, 64)
	in[16] = 4
	binary.BigEndian.PutUint32(in[20:], table)
	mustCommand(t, master, 0x931, in)
	replacement, rg := managedTable(t, master, 4, true, false)
	if replacement != table {
		t.Fatal("test did not reuse the table ID")
	}
	mustCommand(t, master, 0x936, managedRule(replacement, rg, 0, 4, hostVport, 0, 4, 0, uplinkVport))
	p.link[1].drain(master)
	if len(p.wire[0].tx) != 0 {
		t.Fatal("old message entered replacement table")
	}
	p.refresh()
	foreignRoot(t, slave, replacement, 2)
	slave.forwardManaged(hostVport, 0, ethernetFrame())
	p.link[1].drain(master)
	if len(p.wire[0].tx) != 1 {
		t.Fatal("fresh target lease did not forward")
	}
}

func TestMultiportHWSForeignDestinationAndActiveRetirement(t *testing.T) {
	p := forwardingPair(t)
	m, mem, localWire, sq, rtc, root := gtaFixture(t)
	m.enabled, m.initialized = false, false
	if err := m.ConfigureMultiportForwarding(p.link[0]); err != nil {
		t.Fatal(err)
	}
	m.enabled, m.initialized = true, true
	if status := m.SetMultiportForwarding(true); status != 0 {
		t.Fatal(status)
	}
	p.m[0], p.mem[0], p.wire[0] = m, mem, localWire
	p.refresh()
	stc := binary.BigEndian.Uint32(m.hwsLeaves[resourceKey{hwsRTC, rtc}].context[32:36])
	foreign := func(owner uint16) []byte {
		in := stcModify(0, stc, 1, 0x86, 3, 0)
		binary.BigEndian.PutUint16(in[48:], owner)
		in[52] = 0x80
		return in
	}
	mustCommand(t, m, 0xa01, foreign(4))
	frame := ethernetFrame()
	postGTA(t, m, mem, sq, gtaWQE(sq, rtc, 0, false, frame))
	gtaRoot(t, m, root)
	forward := func(want int) {
		t.Helper()
		m.forwardManaged(hostVport, 0, frame)
		p.link[0].drain(p.m[1])
		if len(p.wire[1].tx) != want || len(localWire.tx) != 0 {
			t.Fatal("HWS foreign owner output", want, len(p.wire[1].tx), len(localWire.tx))
		}
	}
	forward(1)
	mustCommand(t, m, 0xa01, stcModify(0, stc, 1, 0x83, 3, 0))
	forward(1)
	mustCommand(t, m, 0xa01, foreign(4))
	forward(2)
	ownerStatus(t, m, 0xa01, foreign(6), 16, 3)
	forward(3)
	// Invalid target replacement preserves the published destination, while
	// revoking the shared domain prevents that cached HWS rule from forwarding.
	p.m[1].SetMultiportForwarding(false)
	forward(3)
	p.m[1].SetMultiportForwarding(true)
	p.refresh()
	forward(3)
}

func TestMultiportForeignManagerTagAndRoleRevocation(t *testing.T) {
	p := forwardingPair(t)
	table, group := managedTable(t, p.m[0], 4, true, false)
	p.refresh()
	rule := foreignRule(table, group, 0, hostVport, 0, managerVport, 4)
	set(rule[64:], "flow_context", "flow_tag", 0x123456)
	mustCommand(t, p.m[0], 0x936, rule)
	p.m[0].forwardManaged(hostVport, 0, ethernetFrame())
	if len(p.link[0].outgoing) != 1 || p.link[0].outgoing[0].FlowTag != 0x123456 {
		t.Fatal("foreign manager delivery lost rule flow tag")
	}
	p.link[0].outgoing = nil
	// Even an inconsistent local reconfiguration cannot preserve the prior
	// forwarding binding under a host role or another physical plane.
	p.m[0].embedded = false
	p.m[0].forwardManaged(hostVport, 0, ethernetFrame())
	if p.m[0].multiportForwardingActive() || len(p.m[0].MultiportTargets()) != 0 {
		t.Fatal("host retained manager forwarding authority")
	}
	p.m[0].embedded = true
	p.m[0].plane = 1
	if p.m[0].multiportForwardingActive() || p.m[0].SetMultiportForwarding(true) == 0 {
		t.Fatal("old binding followed another physical plane")
	}
}

func TestMultiportKernelPeerMissCanPrecedeLAGButCannotForwardEarly(t *testing.T) {
	p := forwardingPair(t)
	for _, m := range p.m {
		m.SetMultiportForwarding(false)
		m.enabled, m.initialized = false, false
		if m.plane == 0 {
			if err := m.ConfigureMultiportControl(&pendingBackend{}); err != nil {
				t.Fatal(err)
			}
		}
		if err := m.ConfigureMultiportDriver(); err != nil {
			t.Fatal(err)
		}
		m.enabled, m.initialized = true, true
	}
	p.link[0].snapshot(p.m[1].MultiportTargets())
	p.link[1].snapshot(p.m[0].MultiportTargets())
	m := p.m[0]
	table, group := managedTable(t, m, 4, false, false)
	in := make([]byte, 64)
	in[16] = 4
	binary.BigEndian.PutUint32(in[20:], table)
	binary.BigEndian.PutUint32(in[24:], group)
	mustCommand(t, m, 0x934, in)
	in = make([]byte, 1024)
	in[16] = 4
	binary.BigEndian.PutUint32(in[20:], table)
	binary.BigEndian.PutUint32(in[36:], 7)
	in[63] = 8
	binary.BigEndian.PutUint32(section(in, "create_flow_group_in", "match_criteria")[236:], 0xffff0000)
	group = mustCommand(t, m, 0x933, in)
	rule := foreignRule(table, group, 0, hostVport, 0, managerVport, 4)
	binary.BigEndian.PutUint32(section(rule[64:], "flow_context", "match_value")[236:], 0x10020000)
	mustCommand(t, m, 0x936, rule)
	entry := m.tables[table].entries[0]
	packet := flowPacket{frame: ethernetFrame()}
	m.sendMultiport(entry, packetMatch(packet.frame), &packet, 0)
	if len(p.link[0].outgoing) != 0 {
		t.Fatal("bootstrap rule forwarded before LAG")
	}
	if status := m.SetMultiportForwarding(true); status != 0 {
		t.Fatal(status)
	}
	m.sendMultiport(entry, packetMatch(packet.frame), &packet, 0)
	if len(p.link[0].outgoing) != 1 {
		t.Fatal("bootstrap rule failed after first activation")
	}
	m.SetMultiportForwarding(false)
	m.SetMultiportForwarding(true)
	m.sendMultiport(entry, packetMatch(packet.frame), &packet, 0)
	if len(p.link[0].outgoing) != 1 {
		t.Fatal("old bootstrap rule survived mode revocation")
	}
	m.SetMultiportForwarding(false)
	// An unpublished VF still cannot become a setup destination.
	for _, port := range []uint32{1} {
		rule = foreignRule(table, group, 1, hostVport, 0, port, 4)
		if out := firmware(t, m, 0x936, rule, 16); out[0] != 3 {
			t.Fatal("early foreign data-plane output accepted")
		}
	}
}

func TestMultiportKernelSetupRejectsUserspaceAndUnknownResources(t *testing.T) {
	p := forwardingPair(t)
	m := p.m[0]
	m.SetMultiportForwarding(false)
	m.multiportDriver = true
	p.link[0].snapshot(p.m[1].MultiportTargets())
	entry := &flowEntry{action: 4, kind: 0, destination: uplinkVport}
	if !m.bindMultiportKernelSetup(entry, 4, &flowTable{owner: 0}) {
		t.Fatal("kernel representor setup rejected")
	}
	packet := flowPacket{frame: ethernetFrame()}
	m.sendMultiport(entry, packetMatch(packet.frame), &packet, 0)
	if len(p.link[0].outgoing) != 0 {
		t.Fatal("early representor output forwarded")
	}
	if m.bindMultiportKernelSetup(entry, 4, &flowTable{owner: 7}) {
		t.Fatal("userspace setup authority")
	}
	if m.bindMultiportKernelSetup(entry, 6, &flowTable{}) {
		t.Fatal("foreign board accepted")
	}
	entry.kind, entry.destination = 1, 17
	if m.bindMultiportKernelSetup(entry, 4, &flowTable{}) {
		t.Fatal("early foreign table continuation accepted")
	}
	m.multiportDriver = false
	entry.kind, entry.destination = 0, uplinkVport
	if m.bindMultiportKernelSetup(entry, 4, &flowTable{}) {
		t.Fatal("unconfigured switch accepted setup")
	}
}

func TestMultiportKernelHostSetupResolvesOnlyOnExplicitActivation(t *testing.T) {
	p := forwardingPair(t)
	m := p.m[0]
	m.SetMultiportForwarding(false)
	m.multiportDriver = true
	p.link[0].snapshot(nil)
	entry := &flowEntry{action: 4, kind: 0, destination: hostVport}
	if !m.bindMultiportKernelSetup(entry, 4, &flowTable{owner: 0}) || entry.targetLease != 0 {
		t.Fatal("physical host setup must precede frontend presence")
	}
	m.tables[500] = &flowTable{kind: 4, entries: map[uint32]*flowEntry{0: entry}}
	p.link[0].snapshot([]MultiportTarget{{Deliver: true, ID: hostVport, Lease: 123}})
	if status := m.SetMultiportForwarding(true); status != 0 || entry.targetLease != 123 {
		t.Fatal("activation did not resolve detached host target")
	}
	packet := flowPacket{frame: ethernetFrame()}
	m.sendMultiport(entry, packetMatch(packet.frame), &packet, 0)
	if len(p.link[0].outgoing) != 1 {
		t.Fatal("activated host setup did not forward")
	}
	p.link[0].snapshot([]MultiportTarget{{Deliver: true, ID: hostVport, Lease: 124}})
	m.sendMultiport(entry, packetMatch(packet.frame), &packet, 0)
	if len(p.link[0].outgoing) != 1 {
		t.Fatal("old rule acquired replacement host authority")
	}
}

func TestMultiportKernelSetupCannotRebindAfterChannelReplacement(t *testing.T) {
	p := forwardingPair(t)
	m := p.m[0]
	m.SetMultiportForwarding(false)
	m.multiportDriver = true
	p.link[0].snapshot([]MultiportTarget{{Deliver: true, ID: hostVport, Lease: 123}})
	entry := &flowEntry{action: 4, kind: 0, destination: hostVport}
	if !m.bindMultiportKernelSetup(entry, 4, &flowTable{}) {
		t.Fatal("setup")
	}
	m.tables[500] = &flowTable{kind: 4, entries: map[uint32]*flowEntry{0: entry}}
	p.link[0].session[1]++ // Replacement sibling may reuse the same numeric lease.
	if status := m.SetMultiportForwarding(true); status != 0 {
		t.Fatal(status)
	}
	packet := flowPacket{frame: ethernetFrame()}
	m.sendMultiport(entry, packetMatch(packet.frame), &packet, 0)
	if entry.targetLease != 0 || len(p.link[0].outgoing) != 0 {
		t.Fatal("old setup acquired replacement channel authority")
	}
}

func TestMultiportEgressACLReturnsPeerUplinkMissToOwningManager(t *testing.T) {
	p := forwardingPair(t)
	m := p.m[0]
	m.multiportDriver = true
	selectPort := func(in []byte) { in[8] = 0x80; binary.BigEndian.PutUint16(in[10:], managerVport); in[16] = 2 }
	in := make([]byte, 64)
	selectPort(in)
	set(in[24:], "flow_table_context", "log_size", 2)
	table := mustCommand(t, m, 0x930, in)
	in = make([]byte, 1024)
	selectPort(in)
	binary.BigEndian.PutUint32(in[20:], table)
	binary.BigEndian.PutUint32(in[36:], 2)
	in[63] = 2
	in[24] = 0x80
	mask := section(in, "create_flow_group_in", "match_criteria")
	set(mask[64:], "fte_match_set_misc", "source_port", 0xffff)
	set(mask[64:], "fte_match_set_misc", "source_eswitch_owner_vhca_id", 0xffff)
	group := mustCommand(t, m, 0x933, in)
	in = make([]byte, 64)
	selectPort(in)
	binary.BigEndian.PutUint32(in[20:], table)
	mustCommand(t, m, 0x92f, in)
	rule := foreignRule(table, group, 0, uplinkVport, 0, managerVport, 4)
	selectPort(rule)
	value := section(rule[64:], "flow_context", "match_value")
	set(value[64:], "fte_match_set_misc", "source_eswitch_owner_vhca_id", 4)
	mustCommand(t, m, 0x936, rule)
	match := packetMatch(ethernetFrame())
	set(match[64:], "fte_match_set_misc", "source_port", uplinkVport)
	set(match[64:], "fte_match_set_misc", "source_eswitch_owner_vhca_id", 4)
	packet := flowPacket{frame: ethernetFrame()}
	m.deliverManagedFlow(&flowEntry{kind: 0, destination: managerVport, flowTag: 42}, match, &packet, 1)
	if len(p.link[0].outgoing) != 1 || p.link[0].outgoing[0].Vport != managerVport || p.link[0].outgoing[0].SourceOwner != 4 || p.link[0].outgoing[0].FlowTag != 42 {
		t.Fatal("egress did not bounce foreign uplink miss with its original owner/tag")
	}
	// A packet from another source does not match the peer-specific bounce.
	set(match[64:], "fte_match_set_misc", "source_eswitch_owner_vhca_id", 2)
	packet = flowPacket{frame: ethernetFrame()}
	m.deliverManagedFlow(&flowEntry{kind: 0, destination: managerVport}, match, &packet, 1)
	if len(p.link[0].outgoing) != 1 {
		t.Fatal("egress source-owner match ignored")
	}
	// DROP at the owning egress ACL suppresses delivery and peer forwarding.
	in = make([]byte, 64)
	selectPort(in)
	binary.BigEndian.PutUint32(in[20:], table)
	mustCommand(t, m, 0x938, in)
	rule = rule[:832]
	set(rule[64:], "flow_context", "action", 2)
	set(rule[64:], "flow_context", "destination_list_size", 0)
	mustCommand(t, m, 0x936, rule)
	set(match[64:], "fte_match_set_misc", "source_eswitch_owner_vhca_id", 4)
	packet = flowPacket{frame: ethernetFrame()}
	m.deliverManagedFlow(&flowEntry{kind: 0, destination: managerVport}, match, &packet, 1)
	if len(p.link[0].outgoing) != 1 {
		t.Fatal("egress DROP ignored")
	}
	m.resetResources()
	if len(m.egressRoots) != 0 {
		t.Fatal("reset retained egress roots")
	}
}

func TestMultiportVportLAGUsesMasterDMAAndRejectsOldActivation(t *testing.T) {
	p := forwardingPair(t)
	master, slave := p.m[0], p.m[1]
	td := mustCommand(t, master, 0x816, make([]byte, 16))
	in := make([]byte, 272)
	set(in[32:], "tirc", "transport_domain", uint64(td))
	set(in[32:], "tirc", "inline_rqn", 1)
	tir := mustCommand(t, master, 0x900, in)
	nic, group := managedTable(t, master, 0, true, false)
	mustCommand(t, master, 0x936, managedRule(nic, group, 0, 0, uplinkVport, 0, 4, 2, tir))
	wqe := p.mem[0].data[0x51000:0x51010]
	binary.BigEndian.PutUint32(wqe, 16384)
	binary.BigEndian.PutUint32(wqe[4:], 0x144)
	binary.BigEndian.PutUint64(wqe[8:], 0x61000)
	binary.BigEndian.PutUint32(p.mem[0].data[0x30018:], 1)
	p.refresh()
	for _, m := range p.m {
		if status := m.SetMultiportVportLAG(true, 1); status != 0 {
			t.Fatal(status)
		}
	}
	match := packetMatch(ethernetFrame())
	set(match[64:], "fte_match_set_misc", "source_port", uplinkVport)
	set(match[64:], "fte_match_set_misc", "source_eswitch_owner_vhca_id", 4)
	beforeSlave := bytes.Clone(p.mem[1].data)
	packet := flowPacket{frame: ethernetFrame()}
	slave.deliverManagedFlow(&flowEntry{kind: 0, destination: managerVport}, match, &packet, 0)
	if len(p.link[1].outgoing) != 1 || master.cqs[2].producer != 0 {
		t.Fatal("slave executed master DMA or failed to queue")
	}
	old := p.link[1].outgoing[0]
	p.link[1].outgoing = nil
	master.SetMultiportVportLAG(false, 0)
	master.SetMultiportVportLAG(true, 3)
	master.ReceiveMultiport(old)
	if master.cqs[2].producer != 0 {
		t.Fatal("old vport activation delivered into new NIC queues")
	}
	slave.SetMultiportVportLAG(false, 0)
	slave.SetMultiportVportLAG(true, 3)
	packet = flowPacket{frame: ethernetFrame()}
	slave.deliverManagedFlow(&flowEntry{kind: 0, destination: managerVport}, match, &packet, 0)
	p.link[1].drain(master)
	if master.cqs[2].producer != 1 || !bytes.Equal(p.mem[0].data[0x61000:0x61000+60], ethernetFrame()) || !bytes.Equal(beforeSlave, p.mem[1].data) {
		t.Fatal("vport aggregation DMA ownership")
	}
	master.SetMultiportVportLAG(false, 0)
	old.NICGeneration = 3
	master.ReceiveMultiport(old)
	if master.cqs[2].producer != 1 {
		t.Fatal("disabled NIC aggregation admitted packet")
	}
}

func TestMultiportNativeNICDemuxNamespaceUsesMissAndRevokes(t *testing.T) {
	p := forwardingPair(t)
	m := p.m[0]
	m.multiportDriver = true
	if status := m.SetMultiportVportLAG(true, 1); status != 0 {
		t.Fatal(status)
	}
	nic, group := managedTable(t, m, 0, true, false)
	mustCommand(t, m, 0x936, managedRule(nic, group, 0, 0, hostVport, 0, 2, 0, 0))
	in := make([]byte, 64)
	in[7] = 1
	in[25] = 36
	// Captured real driver request: level at byte25, native next ID at bytes33..35.
	binary.BigEndian.PutUint32(in[32:36], nic)
	table := mustCommand(t, m, 0x930, in)
	packet := flowPacket{frame: ethernetFrame()}
	_, _, end, err := m.walkPacketFlowResult(table, packetMatch(packet.frame), nil, &packet)
	if err != nil || end != flowDrop {
		t.Fatal("NIC demux did not follow its programmed miss chain")
	}
	m.SetMultiportVportLAG(false, 0)
	m.SetMultiportVportLAG(true, 3)
	packet = flowPacket{frame: ethernetFrame()}
	_, _, end, err = m.walkPacketFlowResult(table, packetMatch(packet.frame), nil, &packet)
	if err == nil || end != flowInvalid {
		t.Fatal("old NIC demux table survived vport-LAG replacement")
	}
	m.SetMultiportVportLAG(false, 0)
	if out := firmware(t, m, 0x930, in, 16); out[0] != 3 {
		t.Fatal("demux namespace without active vport LAG")
	}
}

// Released kernels build peer-miss rules through HWS before CREATE_LAG.
// Programming this kernel-owned destination must not authorize early traffic.
func TestMultiportKernelHWSPeerSetupBeforeLAG(t *testing.T) {
	for _, destination := range []uint16{managerVport, uplinkVport} {
		t.Run(fmt.Sprint(destination), func(t *testing.T) {
			p := forwardingPair(t)
			m, mem, wire, sq, rtc, root := gtaFixture(t)
			m.enabled, m.initialized = false, false
			if err := m.ConfigureMultiportForwarding(p.link[0]); err != nil {
				t.Fatal(err)
			}
			m.multiportDriver = true
			m.enabled, m.initialized = true, true
			p.m[0], p.mem[0], p.wire[0] = m, mem, wire
			p.refresh()
			stc := binary.BigEndian.Uint32(m.hwsLeaves[resourceKey{hwsRTC, rtc}].context[32:36])
			action := byte(0x85)
			if destination == uplinkVport {
				action = 0x86
			}
			in := stcModify(0, stc, 1, action, 3, 0)
			binary.BigEndian.PutUint16(in[48:], 4)
			binary.BigEndian.PutUint16(in[50:], destination)
			in[52] = 0x80
			var ctx [128]byte
			copy(ctx[:], in[16:])
			var candidate flowEntry
			if m.bindKernelSTCSetup(&candidate, ctx, 7) {
				t.Fatal("userspace acquired pre-LAG authority")
			}
			bad := ctx
			binary.BigEndian.PutUint16(bad[32:], 6)
			if m.bindKernelSTCSetup(&candidate, bad, 0) {
				t.Fatal("unrelated switch acquired setup authority")
			}
			mustCommand(t, m, 0xa01, in)
			frame := ethernetFrame()
			postGTA(t, m, mem, sq, gtaWQE(sq, rtc, 0, false, frame))
			if mem.data[0x4003f] != 0 {
				t.Fatalf("GTA failed: %x", mem.data[0x40000:0x40040])
			}
			gtaRoot(t, m, root)
			m.forwardManaged(hostVport, 0, frame)
			if len(p.link[0].outgoing) != 0 {
				t.Fatal("kernel HWS forwarded before activation")
			}
			if status := m.SetMultiportForwarding(true); status != 0 {
				t.Fatal(status)
			}
			m.forwardManaged(hostVport, 0, frame)
			if len(p.link[0].outgoing) != 1 || p.link[0].outgoing[0].Vport != destination {
				t.Fatal("activated peer miss did not forward")
			}
			m.SetMultiportForwarding(false)
			m.SetMultiportForwarding(true)
			m.forwardManaged(hostVport, 0, frame)
			if len(p.link[0].outgoing) != 1 {
				t.Fatal("old setup revived after new activation")
			}

		})
	}
}

func TestMultiportSharedRootCanTargetKernelHWS(t *testing.T) {
	p := forwardingPair(t)
	m, mem, wire, sq, rtc, root := gtaFixture(t)
	m.enabled, m.initialized = false, false
	if err := m.ConfigureMultiportForwarding(p.link[0]); err != nil {
		t.Fatal(err)
	}
	m.enabled, m.initialized = true, true
	if status := m.SetMultiportForwarding(true); status != 0 {
		t.Fatal(status)
	}
	p.m[0], p.mem[0], p.wire[0] = m, mem, wire
	frame := ethernetFrame()
	postGTA(t, m, mem, sq, gtaWQE(sq, rtc, 0, false, frame))
	gtaRoot(t, m, root)
	p.refresh()
	foreignRoot(t, p.m[1], root, 2)
	p.m[1].forwardManaged(hostVport, 0, frame)
	p.link[1].drain(m)
	if len(wire.tx) != 1 || !bytes.Equal(wire.tx[0], frame) || len(p.wire[1].tx) != 0 {
		t.Fatal("kernel HWS root did not execute on owner")
	}
	m.tables[root].owner = 7
	if m.localMultiportTarget(false, root) != 0 {
		t.Fatal("userspace HWS table exported")
	}
}

func TestMultiportForeignSFLeaseAndReceiverDMA(t *testing.T) {
	p := forwardingPair(t)
	receiver := p.m[1]
	receiver.enabled = false
	if err := receiver.DeclareSFs(); err != nil {
		t.Fatal(err)
	}
	receiver.enabled = true
	const port = uint16(SFBaseID + 3)
	mustCommand(t, receiver, opAllocSF, sfRequest(port, 16))
	child := receiver.sfFor(port).model
	child.enabled, child.initialized = true, true
	receiver.setSFState(port, sfInUse)
	packetFixtureModel(t, child, p.mem[1])
	td := mustCommand(t, child, 0x816, make([]byte, 16))
	in := make([]byte, 272)
	set(in[32:], "tirc", "transport_domain", uint64(td))
	set(in[32:], "tirc", "inline_rqn", 1)
	tir := mustCommand(t, child, 0x900, in)
	nic, group := managedTable(t, child, 0, false, false)
	mustCommand(t, child, 0x936, managedRule(nic, group, 0, 0, 0, 0, 4, 2, tir))
	wqe := p.mem[1].data[0x51000:0x51010]
	binary.BigEndian.PutUint32(wqe, 16384)
	binary.BigEndian.PutUint32(wqe[4:], 0x144)
	binary.BigEndian.PutUint64(wqe[8:], 0x61000)
	binary.BigEndian.PutUint32(p.mem[1].data[0x30018:], 1)
	p.refresh()
	entry := &flowEntry{action: 4, destination: uint32(port)}
	if !p.m[0].bindForeignDestination(entry, 4) {
		t.Fatal("SF destination was not exported")
	}
	packet := flowPacket{frame: ethernetFrame()}
	before := bytes.Clone(p.mem[0].data)
	p.m[0].sendMultiport(entry, packetMatch(packet.frame), &packet, 0)
	if child.cqs[2].producer != 0 {
		t.Fatal("sender executed SF receive DMA")
	}
	p.link[0].drain(receiver)
	if child.cqs[2].producer != 1 || !bytes.Equal(p.mem[1].data[0x61000:0x61000+60], packet.frame) || !bytes.Equal(p.mem[0].data, before) {
		t.Fatal("SF delivery or DMA ownership")
	}
	copy(p.mem[1].data[0x51010:0x51020], wqe)
	binary.BigEndian.PutUint64(p.mem[1].data[0x51018:], 0x62000)
	binary.BigEndian.PutUint32(p.mem[1].data[0x30018:], 2)
	p.m[0].sendMultiport(entry, packetMatch(packet.frame), &packet, 0)
	oldLease := entry.targetLease
	receiver.setSFState(port, sfAllocated)
	receiver.setSFState(port, sfInUse)
	if receiver.localMultiportTarget(true, uint32(port)) == oldLease {
		t.Fatal("SF teardown retained old lease")
	}
	p.link[0].drain(receiver)
	if child.cqs[2].producer != 1 {
		t.Fatal("queued packet reached recycled SF")
	}
	p.refresh()
	p.m[0].sendMultiport(entry, packetMatch(packet.frame), &packet, 0)
	if len(p.link[0].outgoing) != 0 {
		t.Fatal("old rule acquired new SF authority")
	}
}
