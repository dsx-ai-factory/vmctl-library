//go:build !connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/command"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/multiport"
	"github.com/NVIDIA/vmctl/pkg/device"
	"testing"
)

type fdbPeer struct {
	wire    *multiport.Wire
	queue   *[][]byte
	packets []multiport.Packet
}

func (p *fdbPeer) Epoch() uint64 { return p.wire.Epoch() }
func (p *fdbPeer) send(_ string, b []byte) device.SendResult {
	*p.queue = append(*p.queue, bytes.Clone(b))
	return device.SendQueued
}
func (p *fdbPeer) Transmit(b []byte) device.SendResult { return p.wire.Send(b, p.send) }
func (p *fdbPeer) TransmitPacket(packet multiport.Packet) device.SendResult {
	copyPacket := packet
	copyPacket.Frame = bytes.Clone(packet.Frame)
	p.packets = append(p.packets, copyPacket)
	return p.wire.SendPacket(packet, p.send)
}
func (p *fdbPeer) SetPacketReceiver(f func(multiport.Packet))  { p.wire.SetPacketReceiver(f) }
func (p *fdbPeer) BindRoot(id uint32) *multiport.RootOperation { return p.wire.BindRoot(id) }
func (p *fdbPeer) SetRootReceiver(f func(uint32, uint64) byte) { p.wire.SetRootReceiver(f) }

func TestSharedFDBManagerBounceAndRootLifetime(t *testing.T) {
	master, _, masterHost, masterWire := managedFixture(t)
	slave, _, slaveHost, slaveWire := managedFixture(t)
	master.eswitchManager, slave.eswitchManager = true, true
	slave.plane = 1
	set(slave.caps[:], "cmd_hca_cap", "vhca_id", 4)
	var ab, ba [][]byte
	aw, _ := multiport.NewWire(nil)
	bw, _ := multiport.NewWire(nil)
	a, b := &fdbPeer{wire: aw, queue: &ab}, &fdbPeer{wire: bw, queue: &ba}
	aw.Connect("b")
	bw.Connect("a")
	pump := func() {
		for range 8 {
			aw.Poll(a.send)
			bw.Poll(b.send)
			for _, p := range ab {
				bw.Receive("a", p)
			}
			ab = nil
			for _, p := range ba {
				aw.Receive("b", p)
			}
			ba = nil
		}
	}
	master.enabled, slave.enabled = false, false
	if err := master.ConfigureMultiportUplink(4, a); err != nil {
		t.Fatal(err)
	}
	if err := slave.ConfigureMultiportUplink(2, b); err != nil {
		t.Fatal(err)
	}
	master.enabled, slave.enabled = true, true
	pump()
	if get(master.caps[:], "cmd_hca_cap", "lag_master") != 1 || get(master.caps[:], "cmd_hca_cap", "num_lag_ports") != 2 || get(slave.caps[:], "cmd_hca_cap", "lag_native_fdb_selection") != 1 {
		t.Fatal("complete transport did not enable capabilities")
	}
	// Check the public wire bit used by released driver shared-FDB checks,
	// independently of the protocol layout helper.
	capIn, capOut := make([]byte, 16), make([]byte, 4112)
	master.switchCaps(9, capIn, capOut)
	if capOut[0] != 0 || capOut[16]&1 == 0 {
		t.Fatal("released driver shared ingress prerequisite missing")
	}
	withoutPeer := &Model{embedded: true}
	clear(capOut)
	withoutPeer.switchCaps(9, capIn, capOut)
	if capOut[16]&1 != 0 {
		t.Fatal("shared ingress advertised without complete backend")
	}
	create := make([]byte, 16)
	create[8], create[10] = 0x80, 2

	local, _ := managedTable(t, slave, 4, false, false)
	root, group := managedTable(t, master, 4, false, false)
	mustCommand(t, master, 0x936, managedRule(root, group, 0, 4, 0, 0, 4, 0, managerVport))
	selectPort := func(in []byte) { in[8] = 0x80; binary.BigEndian.PutUint16(in[10:], managerVport); in[16] = 2 }
	in := make([]byte, 64)
	selectPort(in)
	set(in[24:], "flow_table_context", "log_size", 3)
	acl := mustCommand(t, master, 0x930, in)
	in = make([]byte, 1024)
	selectPort(in)
	binary.BigEndian.PutUint32(in[20:], acl)
	binary.BigEndian.PutUint32(in[36:], 7)
	in[24] = 0x80
	in[63] = 2
	set(in[128:], "fte_match_set_misc", "source_port", 0xffff)
	set(in[128:], "fte_match_set_misc", "source_eswitch_owner_vhca_id", 0xffff)
	ag := mustCommand(t, master, 0x933, in)
	in = managedRule(acl, ag, 0, 2, 0, 0, 4, 0, managerVport)
	selectPort(in)
	set(section(in[64:], "flow_context", "match_value")[64:], "fte_match_set_misc", "source_port", hostVport)
	set(section(in[64:], "flow_context", "match_value")[64:], "fte_match_set_misc", "source_eswitch_owner_vhca_id", 4)
	in[836] = 0x80
	binary.BigEndian.PutUint16(in[838:], 4)
	mustCommand(t, master, 0x936, in)
	in = make([]byte, 64)
	selectPort(in)
	binary.BigEndian.PutUint32(in[20:], acl)
	mustCommand(t, master, 0x92f, in)
	// Public driver pairs namespaces and installs manager destinations before LAG.
	param := make([]byte, 16)
	binary.BigEndian.PutUint16(param, 4)
	binary.BigEndian.PutUint16(param[2:], managerVport)
	param[4] = 0x80
	if !master.validSTCDestination(0x85, param) {
		t.Fatal("peer-manager STC rejected before LAG")
	}
	binary.BigEndian.PutUint16(param[2:], hostVport)
	if !master.validSTCDestination(0x85, param) {
		t.Fatal("peer host PF rejected before LAG")
	}
	master.deliverManagedFlow(&flowEntry{destination: hostVport, destinationOwner: 4, destinationEpoch: master.remoteDestinationEpoch(hostVport)}, packetMatch(ethernetFrame()), &flowPacket{frame: ethernetFrame()}, 0)
	pump()
	if len(slaveHost.tx) != 1 || len(masterHost.tx) != 0 || !bytes.Equal(slaveHost.tx[0], ethernetFrame()) {
		t.Fatal("remote host packet did not stay on peer host wire")
	}
	a.packets = nil
	if !master.validSTCDestination(0x86, param) {
		t.Fatal("peer wire rule rejected before LAG")
	}
	wireHit := &flowEntry{destination: uplinkVport, destinationOwner: 4, destinationEpoch: master.remoteDestinationEpoch(uplinkVport)}
	wirePacket := &flowPacket{frame: ethernetFrame()}
	master.deliverManagedFlow(wireHit, packetMatch(wirePacket.frame), wirePacket, 0)
	if len(ab) != 0 {
		t.Fatal("wire transmission allowed before LAG")
	}
	ownerStatus(t, master, 0x844, make([]byte, 16), 16, 8)
	ownerStatus(t, master, 0x840, create, 16, 0)
	bind := make([]byte, 64)
	binary.BigEndian.PutUint16(bind, 0x92f)
	bind[16] = 4
	binary.BigEndian.PutUint32(bind[20:], root)
	bind[28] = 0x80
	binary.BigEndian.PutUint16(bind[30:], 2)
	out := make([]byte, 16)
	err := slave.dispatch(bind, out)
	var pending *command.Pending
	if !errors.As(err, &pending) {
		t.Fatalf("root not deferred: %v status %x", err, out[0])
	}
	if slave.remoteRoot != 0 || pending.Poll(out) {
		t.Fatal("root committed before acknowledgment")
	}
	pump()
	if !pending.Poll(out) || out[0] != 0 || slave.remoteRoot != root || !master.peerRootPinned(root) {
		t.Fatal("root binding failed", out[0])
	}
	ownerStatus(t, master, 0x843, make([]byte, 16), 16, 6)
	frame := ethernetFrame()
	metadata := [32]byte{7, 8, 9}
	slave.forwardManagedMetadata(hostVport, 17, frame, &metadata, 0x1234, 0x5678)
	pump()
	if len(a.packets) != 1 || a.packets[0].Kind != multiport.ManagerPacket || a.packets[0].RegisterB != 0x1234 || a.packets[0].FlowTag != 0x5678 || a.packets[0].Metadata != metadata || !bytes.Equal(a.packets[0].Frame, frame) {
		t.Fatal("manager bounce lost steering context", a.packets)
	}
	if len(masterWire.tx) != 0 || len(slaveWire.tx) != 0 {
		t.Fatal("manager packet escaped onto a physical wire")
	}
	// Identical source port from the local function must not hit the foreign rule.
	master.forwardManaged(hostVport, 17, frame)
	pump()
	if len(a.packets) != 1 {
		t.Fatal("local source bounced to sibling")
	}
	// A new binding to the same table must reject delayed packets from the old binding.
	oldPacket := b.packets[0]
	clear(out)
	err = slave.dispatch(bind, out)
	if !errors.As(err, &pending) {
		t.Fatal(err)
	}
	pump()
	if !pending.Poll(out) || out[0] != 0 {
		t.Fatal("rebind failed")
	}
	master.receiveMultiportPacket(oldPacket)
	pump()
	if len(a.packets) != 1 {
		t.Fatal("old root token survived rebind")
	}
	// The active sender picks up the new binding token.
	slave.forwardManagedMetadata(hostVport, 17, frame, &metadata, 0x1234, 0x5678)
	pump()
	if len(a.packets) != 2 {
		t.Fatal("fresh binding did not forward")
	}
	// Vport LAG must run the master's receive pipeline before demultiplexing
	// back to the slave. A DROP ahead of the demux must suppress the packet.
	malformedVport := make([]byte, 16)
	malformedVport[8] = 1
	ownerStatus(t, master, 0x844, malformedVport, 16, 3)
	ownerStatus(t, master, 0x844, make([]byte, 16), 16, 0)
	ownerStatus(t, master, 0x844, make([]byte, 16), 16, 9)
	dropNIC, dropGroup := managedTable(t, master, 0, false, false)
	mustCommand(t, master, 0x936, managedRule(dropNIC, dropGroup, 0, 0, 0, 0, 2, 0, 0))
	slave.forwardManagedMetadata(hostVport, 17, frame, &metadata, 0x1234, 0x5678)
	pump()
	if len(a.packets) != 2 {
		t.Fatal("vport LAG bypassed master NIC DROP")
	}
	demuxIn := make([]byte, 64)
	demuxIn[7] = 1
	set(demuxIn[24:], "flow_table_context", "lag_master_next_table_id", uint64(dropNIC))
	demux := mustCommand(t, master, 0x930, demuxIn)
	nicRoot := make([]byte, 64)
	binary.BigEndian.PutUint32(nicRoot[20:], demux)
	mustCommand(t, master, 0x92f, nicRoot)
	slave.forwardManagedMetadata(hostVport, 17, frame, &metadata, 0x1234, 0x5678)
	pump()
	if len(a.packets) != 3 || a.packets[2].FlowTag != 0x5678 || a.packets[2].RegisterB != 0x1234 || !bytes.Equal(a.packets[2].Frame, frame) {
		t.Fatal("LAG demux did not preserve slave receive packet")
	}
	// A local source follows the continuation; a foreign owner is rejected.
	localMatch := packetMatch(frame)
	set(localMatch[64:128], "fte_match_set_misc", "source_eswitch_owner_vhca_id", 2)
	_, _, end, err := master.walkPacketFlowResult(demux, localMatch, nil, &flowPacket{frame: frame})
	if err != nil || end != flowDrop {
		t.Fatal("local demux continuation", end, err)
	}
	set(localMatch[64:128], "fte_match_set_misc", "source_eswitch_owner_vhca_id", 6)
	if _, _, _, err = master.walkPacketFlowResult(demux, localMatch, nil, &flowPacket{frame: frame}); err == nil {
		t.Fatal("foreign demux source accepted")
	}
	ownerStatus(t, master, 0x845, make([]byte, 16), 16, 6)
	modifyDemux := make([]byte, 64)
	binary.BigEndian.PutUint32(modifyDemux[12:], 1<<15)
	binary.BigEndian.PutUint32(modifyDemux[20:], demux)
	set(modifyDemux[24:], "flow_table_context", "lag_master_next_table_id", uint64(demux))
	ownerStatus(t, master, 0x93c, modifyDemux, 16, 3)
	set(modifyDemux[24:], "flow_table_context", "lag_master_next_table_id", 0)
	ownerStatus(t, master, 0x93c, modifyDemux, 16, 0)
	ownerStatus(t, master, 0x931, nicRoot, 16, 0)
	ownerStatus(t, master, 0x845, make([]byte, 16), 16, 0)
	ownerStatus(t, master, 0x845, make([]byte, 16), 16, 9)
	// An unrelated owner must never install an egress bounce.
	bad := managedRule(acl, ag, 1, 2, 0, 0, 4, 0, managerVport)
	selectPort(bad)
	bad[836] = 0x80
	binary.BigEndian.PutUint16(bad[838:], 6)
	ownerStatus(t, master, 0x936, bad, 16, 3)
	// Removing entries does not remove the independent remote-root reference.
	delete(master.tables[root].entries, 0)
	clear(master.tables[root].groups)
	destroy := make([]byte, 64)
	destroy[16] = 4
	binary.BigEndian.PutUint32(destroy[20:], root)
	ownerStatus(t, master, 0x931, destroy, 16, 6)
	// Restore the slave's local root, waiting for the master to release its pin.
	restore := make([]byte, 64)
	binary.BigEndian.PutUint16(restore, 0x92f)
	restore[16] = 4
	binary.BigEndian.PutUint32(restore[20:], local)
	clear(out)
	err = slave.dispatch(restore, out)
	if !errors.As(err, &pending) {
		t.Fatal("restore not deferred", err)
	}
	pump()
	if !pending.Poll(out) || out[0] != 0 || slave.remoteRoot != 0 || master.peerRootPinned(root) {
		t.Fatal("remote root not released")
	}
	ownerStatus(t, master, 0x931, destroy, 16, 0)
}

func TestEgressACLAllocatedSFAndHostPolicy(t *testing.T) {
	sf, _ := sfManager(t)
	mustCommand(t, sf, 0x113, sfRequest(0x8000, 16))
	captured, _ := hex.DecodeString("09300000000000008000800000000000020000000000000000040000000000000000000000000000000000000000000000000000000000000000000000000000")
	mustCommand(t, sf, 0x930, captured)
	m, _, host, _ := managedFixture(t)
	m.eswitchManager = true
	in := make([]byte, 64)
	in[8], in[16], in[27] = 0x80, 2, 3
	table := mustCommand(t, m, 0x930, in)
	in = make([]byte, 1024)
	in[8], in[16] = 0x80, 2
	binary.BigEndian.PutUint32(in[20:], table)
	binary.BigEndian.PutUint32(in[36:], 7)
	group := mustCommand(t, m, 0x933, in)
	in = make([]byte, 64)
	in[8], in[16] = 0x80, 2
	binary.BigEndian.PutUint32(in[20:], table)
	mustCommand(t, m, 0x92f, in)
	rule := managedRule(table, group, 0, 2, 0, 0, 2, 0, 0)
	rule[8] = 0x80
	mustCommand(t, m, 0x936, rule)
	m.forwardManaged(uplinkVport, 0, ethernetFrame())
	if len(host.tx) != 0 {
		t.Fatal("host egress DROP ignored")
	}
	rule = managedRule(table, group, 0, 2, 0, 0, 1, 0, 0)
	rule[8], rule[7] = 0x80, 1
	mustCommand(t, m, 0x936, rule)
	m.forwardManaged(uplinkVport, 0, ethernetFrame())
	if len(host.tx) != 1 {
		t.Fatal("host egress ALLOW not delivered")
	}
}

func TestSharedFDBKernelRTCRoot(t *testing.T) {
	m, mem, wire, sq, rtc, root := gtaFixture(t)
	peer := &siblingWire{epoch: 23, wire: &testLink{}}
	m.enabled = false
	if err := m.ConfigureMultiportUplink(4, peer); err != nil {
		t.Fatal(err)
	}
	m.enabled = true
	activateMultiport(t, m)
	if !m.tables[root].rtc || m.tables[root].owner != 0 {
		t.Fatal("fixture is not a kernel RTC root")
	}
	frame := ethernetFrame()
	postGTA(t, m, mem, sq, gtaWQE(sq, rtc, 0, false, frame))
	if status := m.bindPeerRoot(root, 7); status != 0 {
		t.Fatal("kernel RTC root rejected", status)
	}
	packet := multiport.Packet{Kind: multiport.FDBPacket, Hops: 1, Table: root, RootToken: 7, Frame: frame}
	set(packet.Misc[:], "fte_match_set_misc", "source_port", hostVport)
	set(packet.Misc[:], "fte_match_set_misc", "source_eswitch_owner_vhca_id", 4)
	m.receiveMultiportPacket(packet)
	if len(wire.tx) != 1 || !bytes.Equal(wire.tx[0], frame) {
		t.Fatal("remote ingress did not execute kernel RTC")
	}
}
