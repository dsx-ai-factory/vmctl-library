// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/mpesw"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/peerpacket"
)

// MultiportLink supplies an authenticated sibling session and detached target
// inventory. Implementations must cache peer metadata locally; none of these
// calls may enter another model or access another frontend's guest memory.
type MultiportLink interface {
	MultiportSession() (uint64, uint64)
	MultiportTarget(deliver bool, id uint32) uint64
	SendMultiport(mpesw.Packet) bool
}

type MultiportTarget = mpesw.Target

type multiportTargetKey struct {
	deliver bool
	id      uint32
}
type multiportTargetLease struct {
	table         *flowTable
	child         *Model
	nonce, serial uint64
}
type multiportForwarding struct {
	vportLAG           bool
	vportGeneration    uint64
	plane              uint8
	link               MultiportLink
	session            [2]uint64
	generation, serial uint64
	enabled            bool
	targets            map[multiportTargetKey]multiportTargetLease
	root               *flowEntry
}

// ConfigureMultiportForwarding binds transport before driver probe. Capabilities
// remain unchanged until the complete shared-FDB control path is implemented.
func (m *Model) ConfigureMultiportForwarding(link MultiportLink) error {
	if m.multiportUplink != nil || link == nil || m.enabled || m.initialized || !m.embedded || !m.eswitchManager || m.connectX9 || m.plane > 1 || m.multiportForward != nil {
		return fmt.Errorf("invalid or late BF4 multiport forwarding configuration")
	}
	m.multiportForward = &multiportForwarding{plane: m.plane, link: link, targets: make(map[multiportTargetKey]multiportTargetLease)}
	return nil
}

// SetMultiportForwarding is the owner-side mode transition for the coordinated LAG
// backend. Each activation binds one channel session and a fresh rule generation.
func (m *Model) SetMultiportForwarding(enabled bool) byte {
	f := m.multiportForward
	if f == nil {
		return 2
	}
	if !enabled {
		m.resetMultiportForwarding()
		return 0
	}
	if !m.enabled || !m.initialized || !m.embedded || !m.eswitchManager || m.connectX9 || m.plane != f.plane {
		return 4
	}
	a, b := f.link.MultiportSession()
	if a == 0 || b == 0 {
		return 4
	}
	if f.enabled && f.session == [2]uint64{a, b} {
		return 0
	}
	if f.enabled {
		m.resetMultiportForwarding()
	}
	if f.generation == ^uint64(0) {
		return 0xf
	}
	f.generation++
	// Kernel pairing rules may precede the host frontend. Resolve their target
	// once on activation, without rebinding a replacement sibling session.
	activate := func(entry *flowEntry) {
		if entry.kernelMultiportSetup && entry.foreignGeneration == f.generation {
			oldLease := entry.targetLease
			entry.targetLease = 0
			if entry.multiportSetupSession == [2]uint64{a, b} {
				current := f.link.MultiportTarget(true, entry.destination)
				if current == oldLease || oldLease == 0 && entry.destination == hostVport {
					entry.targetLease = current
				}
			}
		}
	}
	for _, table := range m.tables {
		if table.kind == 4 && table.owner == 0 {
			for _, entry := range table.entries {
				activate(entry)
			}
		}
	}
	for key, rtc := range m.hwsLeaves {
		if key.kind != hwsRTC || rtc.owner != 0 {
			continue
		}
		for _, entry := range rtc.entries {
			activate(&entry.flow)
		}
		for _, entry := range rtc.indexed {
			activate(&entry.flow)
		}
	}
	f.session, f.enabled = [2]uint64{a, b}, true
	return 0
}
func (m *Model) resetMultiportForwarding() {
	if f := m.multiportForward; f != nil {
		f.enabled = false
		f.vportLAG = false
		f.vportGeneration = 0
		f.root = nil
		f.session = [2]uint64{}
		clear(f.targets)
	}
}
func (m *Model) multiportForwardingActive() bool {
	f := m.multiportForward
	if f == nil || !f.enabled || !m.enabled || !m.initialized || !m.embedded || !m.eswitchManager || m.connectX9 || m.plane != f.plane {
		return false
	}
	a, b := f.link.MultiportSession()
	return a != 0 && b != 0 && f.session == [2]uint64{a, b}
}
func (m *Model) siblingSwitchOwner(owner uint16) bool {
	return owner == uint16(4-2*m.plane) && m.multiportForwardingActive()
}

// localMultiportTarget leases only local kernel FDB tables or supported vports.
// Reusing a table ID, reconnecting a host/VF, or resetting the forwarding domain
// changes its lease. Pending messages cannot redirect into a replacement object.
func (m *Model) localMultiportTarget(deliver bool, id uint32) uint64 {
	f := m.multiportForward
	if f == nil || !m.enabled || !m.initialized || !m.embedded || !m.eswitchManager || m.connectX9 || m.plane != f.plane {
		return 0
	}
	var table *flowTable
	var child *Model
	nonce := uint64(1)
	if !deliver {
		table = m.tables[id]
		if table == nil || table.kind != 4 || table.owner != 0 || table.vport != 0 {
			return 0
		}
	} else {
		switch {
		case id == managerVport || id == uplinkVport:
		case id == hostVport:
			if !m.remoteVportPresent || m.remoteVport.Nonce == 0 {
				return 0
			}
			nonce = m.remoteVport.Nonce
		case id > 0 && id <= uint32(m.remoteVFCount):
			v := m.vfVports[id]
			if v == nil || !v.present || v.snapshot.Nonce == 0 {
				return 0
			}
			nonce = v.snapshot.Nonce
		default:
			if id > 0xffff {
				return 0
			}
			sf := m.sfFor(uint16(id))
			if sf == nil || sf.model == nil || sf.Value == sfInvalid || sf.Value == sfTeardown {
				return 0
			}
			child = sf.model
		}
	}
	key := multiportTargetKey{deliver, id}
	old, ok := f.targets[key]
	if ok && old.table == table && old.child == child && old.nonce == nonce {
		return old.serial
	}
	if f.serial == ^uint64(0) {
		return 0
	}
	f.serial++
	f.targets[key] = multiportTargetLease{table: table, child: child, nonce: nonce, serial: f.serial}
	return f.serial
}

// MultiportTargets returns a detached inventory for publication by the owner.
func (m *Model) MultiportTargets() []MultiportTarget {
	if m.multiportForward == nil {
		return nil
	}
	var result []MultiportTarget
	for id := range m.tables {
		if lease := m.localMultiportTarget(false, id); lease != 0 {
			result = append(result, MultiportTarget{Deliver: false, ID: id, Lease: lease})
		}
	}
	for _, port := range []uint32{hostVport, managerVport, uplinkVport} {
		if lease := m.localMultiportTarget(true, port); lease != 0 {
			result = append(result, MultiportTarget{Deliver: true, ID: port, Lease: lease})
		}
	}
	for port := uint32(1); port <= uint32(m.remoteVFCount); port++ {
		if lease := m.localMultiportTarget(true, port); lease != 0 {
			result = append(result, MultiportTarget{Deliver: true, ID: port, Lease: lease})
		}
	}
	for i := range m.sfs {
		port := uint32(SFBaseID + i)
		if lease := m.localMultiportTarget(true, port); lease != 0 {
			result = append(result, MultiportTarget{Deliver: true, ID: port, Lease: lease})
		}
	}
	return result
}
func (m *Model) bindForeignDestination(entry *flowEntry, owner uint16) bool {
	if !m.siblingSwitchOwner(owner) || entry.kind > 1 || entry.destination > 0xffffff || entry.kind == 0 && entry.destination > 0xffff {
		return false
	}
	lease := m.multiportForward.link.MultiportTarget(entry.kind == 0, entry.destination)
	if lease == 0 {
		return false
	}
	entry.destinationOwner, entry.targetLease, entry.foreignGeneration = owner, lease, m.multiportForward.generation
	return true
}
func (m *Model) sendMultiport(entry *flowEntry, match [512]byte, packet *flowPacket, hops byte) {
	m.sendMultiportKind(entry, match, packet, hops, false)
}
func (m *Model) sendMultiportKind(entry *flowEntry, match [512]byte, packet *flowPacket, hops byte, nic bool) {
	if !m.siblingSwitchOwner(entry.destinationOwner) || entry.foreignGeneration != m.multiportForward.generation || hops >= 8 {
		return
	}
	deliver := entry.kind == 0
	if entry.targetLease == 0 || m.multiportForward.link.MultiportTarget(deliver, entry.destination) != entry.targetLease {
		return
	}
	budget := 64
	if packet.budget != nil {
		budget = *packet.budget
	}
	if budget < 0 || budget > 64 || !deliver && budget == 0 {
		return
	}
	p := mpesw.Packet{NIC: nic, SourceOwner: uint16(get(match[64:], "fte_match_set_misc", "source_eswitch_owner_vhca_id")), Deliver: deliver, Vport: uint16(entry.destination), TargetLease: entry.targetLease, Budget: byte(budget), Hops: hops + 1, Frame: packet.frame, RegisterB: packet.registerB, FlowTag: packet.flowTag, FDBRX: packet.fdbRX, FDBTX: packet.fdbTX, TagSet: packet.tagSet, SourceVport: uint16(get(match[64:], "fte_match_set_misc", "source_port")), SourceSQN: uint32(get(match[64:], "fte_match_set_misc", "source_sqn"))}
	if nic {
		p.NICGeneration = m.multiportForward.vportGeneration
	}
	if p.SourceOwner == 0 {
		p.SourceOwner = uint16(2 + 2*m.plane)
	}
	if !deliver {
		p.Table = entry.destination
		p.Vport = p.SourceVport
	}
	copy(p.Metadata[:], match[208:240])
	m.multiportForward.link.SendMultiport(p)
}

// ReceiveMultiport runs only after the native channel validates membership and
// both endpoint generations. It validates the receiving owner's current target
// lease and policy, and executes using this model's resources and guest memory.
func (m *Model) ReceiveMultiport(p mpesw.Packet) {
	if !m.multiportForwardingActive() || p.Hops == 0 || p.Hops > 8 || p.Budget > 64 || p.TargetLease == 0 || p.SourceOwner != 2 && p.SourceOwner != 4 || p.SourceSQN > 0xffffff || p.FlowTag > 0xffffff || len(p.Frame) < 14 || len(p.Frame) > peerpacket.MaxFrame {
		return
	}
	id := p.Table
	if p.Deliver {
		if p.Table != 0 {
			return
		}
		id = uint32(p.Vport)
	} else if p.Table == 0 || p.Budget == 0 {
		return
	}
	if m.localMultiportTarget(p.Deliver, id) != p.TargetLease {
		return
	}
	match := packetMatch(p.Frame)
	copy(match[208:240], p.Metadata[:])
	set(match[64:], "fte_match_set_misc", "source_port", uint64(p.SourceVport))
	set(match[64:], "fte_match_set_misc", "source_sqn", uint64(p.SourceSQN))
	set(match[64:], "fte_match_set_misc", "source_eswitch_owner_vhca_id", uint64(p.SourceOwner))
	budget := int(p.Budget)
	packet := flowPacket{frame: p.Frame, registerB: p.RegisterB, flowTag: p.FlowTag, fdbRX: p.FDBRX, fdbTX: p.FDBTX, tagSet: p.TagSet, budget: &budget}
	if p.NIC != (p.NICGeneration != 0) {
		return
	}
	if p.NIC {
		if p.NICGeneration != m.multiportForward.vportGeneration || !p.Deliver || p.Vport != managerVport || m.plane != 0 || !m.multiportForward.vportLAG {
			return
		}
		packet.egressHandled = true // NIC aggregation follows eswitch egress once.
	}
	if p.Deliver {
		m.deliverManagedFlow(&flowEntry{destination: id}, match, &packet, p.Hops)
	} else {
		m.forwardManagedTable(p.Table, match, &packet, p.Hops)
	}
}

// The kernel programs a slave FDB root using SET_FLOW_TABLE_ROOT with the
// master VHCA selector. The target inventory is metadata received beforehand
// from that authenticated sibling; no foreign model or DMA is consulted here.
func (m *Model) multiportRootCommand(in, out []byte) error {
	if len(in) != 64 || len(out) < 16 {
		m.resourceFailure(out, 3)
		return nil
	}
	clean := bytes.Clone(in)
	clear(clean[28:32])
	if binary.BigEndian.Uint16(in[2:4]) != 0 || in[16] != 4 || in[28] != 0x80 || in[29] != 0 || !allZero(in[4:16]) || !validFirmwareFlowCommand(0x92f, clean) {
		m.resourceFailure(out, 3)
		return nil
	}
	entry := &flowEntry{kind: 1, destination: binary.BigEndian.Uint32(in[20:24]) & 0xffffff}
	if !m.bindForeignDestination(entry, binary.BigEndian.Uint16(in[30:32])) {
		m.resourceFailure(out, 3)
		return nil
	}
	m.multiportForward.root = entry
	return nil
}

// bindMultiportKernelSetup accepts the kernel's peer slow-path and representor
// outputs during switch pairing, before CREATE_LAG. Each rule remains dormant
// until the immediately following activation. Only kernel-owned FDB outputs to
// an authenticated sibling's published vport qualify; userspace and foreign
// table continuations still require active LAG authority.
func (m *Model) bindMultiportKernelSetup(entry *flowEntry, owner uint16, table *flowTable) bool {
	f := m.multiportForward
	if !m.MultiportAvailable() || f.enabled || table.owner != 0 || entry.action != 4 || entry.kind != 0 || entry.destination > 0xffff || owner != uint16(4-2*m.plane) || f.generation == ^uint64(0) {
		return false
	}
	a, b := f.link.MultiportSession()
	lease := f.link.MultiportTarget(true, entry.destination)
	if a == 0 || b == 0 || lease == 0 && entry.destination != hostVport {
		return false
	}
	entry.kernelMultiportSetup = true
	entry.multiportSetupSession = [2]uint64{a, b}
	entry.destinationOwner, entry.targetLease, entry.foreignGeneration = owner, lease, f.generation+1
	return true
}

// SetMultiportVportLAG enables NIC receive aggregation only after a live LAG.
// The slave emits copied manager traffic; receive DMA stays on the master owner.
func (m *Model) SetMultiportVportLAG(enabled bool, generation uint64) byte {
	if m.multiportForward == nil {
		return 2
	}
	if !enabled {
		m.multiportForward.vportLAG = false
		m.multiportForward.vportGeneration = 0
		return 0
	}
	if !m.multiportForwardingActive() || generation == 0 {
		return 4
	}
	m.multiportForward.vportLAG = true
	m.multiportForward.vportGeneration = generation
	return 0
}
func (m *Model) aggregateMultiportNIC(match [512]byte, packet *flowPacket, hops byte) bool {
	f := m.multiportForward
	if f == nil || !f.vportLAG || m.plane != 1 {
		return false
	}
	if !m.multiportForwardingActive() || !m.managerAvailable() {
		return true
	}
	entry := &flowEntry{kind: 0, destination: managerVport}
	if m.bindForeignDestination(entry, 2) {
		m.sendMultiportKind(entry, match, packet, hops, true)
	}
	return true
}

// The kernel's native NIC LAG namespace creates an owner-local demux table with
// CREATE_FLOW_TABLE opmod1. Its ordinary miss chain reaches that owner's NIC
// steering; copied peer NIC traffic retains source owner/vport metadata.
func (m *Model) multiportDemuxAllowed(in []byte) bool {
	if len(in) != 64 || binary.BigEndian.Uint16(in[2:4]) != 0 || in[16] != 0 || m.plane != 0 || !m.MultiportAvailable() || !m.multiportForwardingActive() || !m.multiportForward.vportLAG {
		return false
	}
	ctx := in[24:64]
	next := m.tables[get32(ctx, "flow_table_context", "lag_master_next_table_id")]
	if next == nil || next.owner != 0 || next.kind != 0 || next.rtc || get(ctx, "flow_table_context", "table_miss_action") != 0 || get(ctx, "flow_table_context", "table_miss_id") != 0 {
		return false
	}
	clean := bytes.Clone(in)
	set(clean[24:], "flow_table_context", "lag_master_next_table_id", 0)
	return validFirmwareFlowCommand(0x930, clean)
}
