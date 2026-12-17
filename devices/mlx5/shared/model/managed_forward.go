// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/statistics"
	"github.com/NVIDIA/vmctl/pkg/device"
	"time"
)

const (
	hostVport    = 0
	managerVport = 0xfffe
	uplinkVport  = 0xffff
)

func managedDestination(port uint32) bool {
	return port == hostVport || port == managerVport || port == uplinkVport
}

// SetManagedLinks binds transport only. Queues and DMA remain owned by the
// manager model. It does not advertise switchdev or grant userspace FDB access.
func (m *Model) SetManagedLinks(host, uplink PacketLink) {
	if !m.embedded {
		return
	}
	m.discardManagedWireQueue()
	m.RebindManagedLinks(host, uplink)
}

// RebindManagedLinks recreates transport handles without dropping saved egress.
func (m *Model) RebindManagedLinks(host, uplink PacketLink) {
	m.managedHostLink, m.managedUplink = host, uplink
	if host != nil && uplink != nil {
		m.SetPacketLink(&managerLink{m})
	} else {
		m.SetPacketLink(nil)
	}
}

type managerLink struct{ m *Model }

func (l *managerLink) TryReceive() ([]byte, bool) { return nil, false }
func (l *managerLink) TryTransmit(frame []byte) bool {
	// SQ transmission supplies its actual SQN at the call site.
	l.m.forwardManaged(managerVport, 0, frame)
	return true
}

// ForwardManaged drains owned packets with bounded work per callback. A full
// destination drops Ethernet after bounded admission; uplink serialization
// retains admitted frames without replaying steering or meter actions.
// Rules execute only on the ECPF frontend, never by accessing host DMA.
func (m *Model) ForwardManaged() {
	if !m.embedded {
		return
	}
	m.flushManagedWireQueue()
	defer m.flushManagedWireQueue()
	for _, input := range []struct {
		port uint16
		link PacketLink
	}{{hostVport, m.managedHostLink}, {uplinkVport, m.managedUplink}} {
		if input.link == nil {
			continue
		}
		for i := 0; i < 256; i++ {
			frame, ok := input.link.TryReceive()
			if !ok {
				break
			}
			m.forwardManaged(input.port, 0, frame)
			device.ReleasePacketConsume(frame)
			if i == 255 && m.notifier != nil {
				m.notifier.Notify()
			}
		}
	}
	for number := uint16(1); number <= m.remoteVFCount; number++ {
		view := m.vfVports[number]
		if view == nil || !view.present || view.link == nil {
			continue
		}
		for budget := 0; budget < 256; budget++ {
			frame, ok := view.link.TryReceive()
			if !ok {
				break
			}
			m.forwardManaged(number, 0, frame)
			device.ReleasePacketConsume(frame)
			if budget == 255 && m.notifier != nil {
				m.notifier.Notify()
			}
		}
	}
}
func (m *Model) forwardManaged(source uint16, sqn uint32, frame []byte) {
	m.forwardManagedMetadata(source, sqn, frame, nil, 0, 0)
}

func (m *Model) forwardManagedMetadata(source uint16, sqn uint32, frame []byte, metadata *[32]byte, registerB, flowTag uint32) {
	m.forwardManagedHops(source, sqn, frame, metadata, registerB, flowTag, 0)
}

func (m *Model) forwardManagedHops(source uint16, sqn uint32, frame []byte, metadata *[32]byte, registerB, flowTag uint32, hops byte) {
	if !m.embedded {
		return
	}
	if sf := m.sfFor(source); sf != nil && (sf.model == nil || sf.Value != sfInUse || !sf.model.linkUp()) {
		return
	}
	if !m.connectX9 && source > 0 && source <= MaxVFs {
		view := m.vfVports[source]
		if source > m.remoteVFCount || view == nil || !view.present || !view.snapshot.Up || view.admin == 0 || !m.hostEnabled {
			return
		}
	}
	if source == hostVport && (m.managedHostLink == nil || !m.hostEnabled || m.remoteAdmin == 0) {
		return
	}
	if source == managerVport && !m.managerAvailable() || source == uplinkVport && !m.uplinkAvailable() {
		return
	}
	if source == hostVport {
		var ok bool
		frame, ok = m.hostCVLAN.transmit(frame)
		if !ok {
			m.stats.Add(statistics.SwitchUnavailable, 1)
			return
		}
	}
	match, allowed, err := m.ingressMatchMetadata(source, sqn, frame, metadata)
	if err != nil {
		m.tracePacketDrop(err)
	}
	if !allowed {
		m.stats.Add(statistics.SwitchNoMatch, 1)
		return
	}

	packet := flowPacket{frame: frame, registerB: registerB, flowTag: flowTag}
	if m.multiportForward != nil && m.multiportForward.root != nil {
		budget := 64
		packet.budget = &budget
		m.sendMultiport(m.multiportForward.root, match, &packet, hops)
		return
	}
	if m.remoteRoot != 0 {
		m.forwardRemoteRoot(match, &packet, hops)
		return
	}
	if m.fdbRoot == 0 {
		destination := uint32(uplinkVport)
		if source == uplinkVport {
			destination = hostVport
		} else if source != hostVport && !(source > 0 && source <= m.remoteVFCount) {
			return
		}
		m.deliverManagedFlow(&flowEntry{destination: destination}, match, &packet, hops)
		return
	}
	budget := 64
	packet.budget = &budget
	m.forwardManagedTable(m.fdbRoot, match, &packet, hops)
}

// Each replica keeps its own action context and remaining path-hop allowance.
// A separate shared budget bounds aggregate replication work. Common actions
// execute once before replication; branch actions/counters
// execute independently, with one synchronous transaction per branch.
func (m *Model) forwardManagedTable(table uint32, match [512]byte, packet *flowPacket, hops byte) {
	evaluation := flowEvaluation{octets: uint64(len(packet.frame)), now: time.Now()}
	effects := flowWalkEffects{evaluation: &evaluation, applyMeters: true}
	hit, match, end, err := m.walkPacketFlowResult(table, match, &effects, packet)
	evaluation.commit()
	if err != nil {
		m.tracePacketDrop(err)
	}
	if err != nil || end != flowHit || hit == nil || len(hit.branches) == 0 && hit.kind != 0 && hit.kind != 2 && hit.destinationOwner == 0 {
		m.stats.Add(statistics.SwitchNoMatch, 1)
		return
	}
	m.deliverManagedFlow(hit, match, packet, hops)
}

func (m *Model) deliverManagedFlow(hit *flowEntry, match [512]byte, packet *flowPacket, hops byte) {
	packet.traceHit("dispatch", 0, match, hit)
	if len(hit.branches) != 0 {
		if packet.replication == nil {
			packet.replication = &replicationBudget{visitsLeft: 16 * 64, branchesLeft: 64}
		}
		work := packet.replication
		for i, table := range hit.branches {
			if work.visitsLeft == 0 || work.branchesLeft == 0 || packet.budget != nil && *packet.budget == 0 {
				work.visitsLeft = 0
				m.stats.Add(statistics.SwitchNoMatch, 1)
				return
			}
			remaining := 64
			if packet.budget != nil {
				remaining = *packet.budget
			}
			work.branchesLeft--
			child := *packet
			// Firmware FDB replication runs nonfinal destinations in RX and
			// the final destination in TX, independently of packet source.
			child.fdbRX = i < len(hit.branches)-1
			child.fdbTX = !child.fdbRX
			child.budget = &remaining
			child.owned = false // A structural edit must not alter another replica's input.
			m.forwardManagedTable(table, match, &child, hops)
		}
		return
	}
	if m.multiportForward != nil && hit.destinationOwner != 0 {
		if hit.kind == 0 && hit.destination == managerVport && !packet.tagSet && packet.flowTag == 0 {
			packet.flowTag = hit.flowTag
		}
		m.sendMultiport(hit, match, packet, hops)
		return
	}
	frame := packet.frame
	destination := hit.destination
	if hit.destinationOwner != 0 {
		if hit.kind != 0 || !m.validRemoteDestination(destination, hit.destinationOwner) ||
			hit.destinationEpoch != m.remoteDestinationEpoch(destination, hit.destinationOwner) {
			m.stats.Add(statistics.SwitchUnavailable, 1)
			return
		}
		if destination != managerVport || !m.multiportVportLag || !m.remoteUplinkAvailable(hit.destinationOwner) {
			if m.transmitMultiportDestination(hit.destinationOwner, destination, match, packet, hops) != device.SendQueued {
				m.stats.Add(statistics.SwitchUnavailable, 1)
			}
			return // A remote destination must never fall back to the local wire.
		}
		// Vport LAG gathers manager receive traffic at the master NIC pipeline.
		// Its demux table sends slave traffic back after shared receive rules.
		packet.egressHandled = true
	}
	if hit.kind == 2 {
		rqn, _ := m.resolveTIR(hit, match)
		rq := m.objects[resourceKey{0x908, rqn}]
		if rq == nil || get(rq.context, "rqc", "state") != 1 {
			m.stats.Add(statistics.RXNoQueue, 1)
			return
		}
		if _, err := m.dispatchReceive(rq, frame, packet.flowTag, packet.registerB, match, hops); err != nil {
			set(rq.context, "rqc", "state", 3)
			m.tracePacketDrop(err)
		}
		return
	}
	if destination == managerVport && !packet.tagSet && packet.flowTag == 0 {
		packet.flowTag = hit.flowTag
	}
	if !packet.egressHandled {
		packet.egressHandled = true
		if root := m.egressRoots[uint16(destination)]; root != 0 {
			evaluation := flowEvaluation{octets: uint64(len(frame)), now: time.Now()}
			effects := flowWalkEffects{evaluation: &evaluation, applyMeters: true}
			rule, nextMatch, end, err := m.walkPacketFlowResult(root, match, &effects, packet)
			evaluation.commit()
			if err != nil {
				m.tracePacketDrop(err)
				return
			}
			if end == flowHit && rule != nil && rule.action&1 == 0 {
				if rule.action&4 != 0 {
					m.deliverManagedFlow(rule, nextMatch, packet, hops)
				}
				return
			}
			if end != flowMiss && end != flowHit {
				return
			}
			match, frame = nextMatch, packet.frame
		}
	}
	if destination == managerVport {
		if m.multiportForward != nil && m.aggregateMultiportNIC(match, packet, hops) {
			return
		}
		if !m.managerAvailable() {
			return
		}
		if !m.managerC0Pass {
			clear(match[236:240])
		}
		rx := &flowPacket{frame: frame, registerB: packet.registerB, flowTag: packet.flowTag}
		receiveHit, receiveMatch, _, err := m.walkPacketFlowResult(m.rootTable, match, nil, rx)
		if err == nil && receiveHit != nil && receiveHit.destinationOwner != 0 {
			if m.multiportForward != nil {
				m.sendMultiport(receiveHit, receiveMatch, rx, hops)
				return
			}
			if m.transmitMultiportDestination(receiveHit.destinationOwner, managerVport, receiveMatch, rx, hops) != device.SendQueued {
				m.stats.Add(statistics.SwitchUnavailable, 1)
			}
			return
		}
		rqn, _ := m.resolveTIR(receiveHit, receiveMatch)
		if err != nil {
			m.tracePacketDrop(err)
			return
		}
		rq := m.objects[resourceKey{0x908, rqn}]
		if rq == nil || get(rq.context, "rqc", "state") != 1 {
			m.stats.Add(statistics.RXNoQueue, 1)
			return
		}
		if _, err := m.dispatchReceive(rq, rx.frame, rx.flowTag, rx.registerB, receiveMatch, hops); err != nil {
			set(rq.context, "rqc", "state", 3)
			m.tracePacketDrop(err)
		}
		return
	}
	var output PacketLink
	switch destination {
	case hostVport:
		if m.managedHostLink == nil || !m.hostEnabled || m.remoteAdmin == 0 {
			return
		}
		var ok bool
		frame, ok = m.hostCVLAN.receive(frame)
		if !ok {
			m.stats.Add(statistics.SwitchUnavailable, 1)
			return
		}
		output = m.managedHostLink
	case uplinkVport:
		if !m.uplinkAvailable() {
			return
		}
		packet.traceState("local_wire", 0, match, "local uplink selected")
		m.transmitManagedWire(frame)
		return
	default:
		if destination > 0 && destination <= uint32(m.remoteVFCount) {
			view := m.vfVports[destination]
			if view == nil || !view.present || !view.snapshot.Up || view.admin == 0 || !m.hostEnabled {
				return
			}
			output = view.link
			if output == nil {
				return
			}
			break
		}
		sf := m.sfFor(uint16(destination))
		if sf == nil || sf.model == nil || sf.Value != sfInUse || !sf.model.initialized || !sf.model.linkUp() {
			return
		}
		child := sf.model
		if !m.sfC0Pass[uint16(destination)] {
			clear(match[236:240])
		}
		rqn, tag, regB, frame, receiveMatch, err := child.steerPacketTagged(match, frame, packet.registerB, packet.flowTag)
		if err != nil {
			child.tracePacketDrop(err)
			return
		}
		rq := child.objects[resourceKey{0x908, rqn}]
		if rq == nil || get(rq.context, "rqc", "state") != 1 {
			return
		}
		if _, err := child.dispatchReceive(rq, frame, tag, regB, receiveMatch, hops); err != nil {
			child.tracePacketDrop(err)
		}
		return
	}
	if result := transmitResult(output, frame); result != device.SendQueued {
		m.stats.Add(statistics.SwitchUnavailable, 1)
	}
}
func (m *Model) validTableMask(kind byte, enabled uint64, mask []byte) bool {
	if kind == 0 || kind == 1 || kind == 2 || kind == 4 {
		allowed := uint64(9)
		if m.embedded && kind != 1 {
			allowed = 11
		}
		if enabled&^allowed != 0 {
			return false
		}
		copyMask := bytes.Clone(mask)
		if enabled&8 == 0 && !allZero(copyMask[208:240]) {
			return false
		}
		clear(copyMask[208:240])
		if m.embedded && enabled&2 != 0 {
			set(copyMask[64:], "fte_match_set_misc", "source_port", 0)
			set(copyMask[64:], "fte_match_set_misc", "source_sqn", 0)
			if kind == 2 || kind == 4 {
				set(copyMask[64:], "fte_match_set_misc", "source_eswitch_owner_vhca_id", 0)
			}
		}
		return validMatchMask(copyMask)
	}
	if !m.embedded || kind != 3 {
		return enabled <= 1 && m.validFlowMask(mask)
	}
	if enabled&^uint64(0xb) != 0 || kind == 3 && enabled&2 != 0 {
		return false
	}
	copyMask := bytes.Clone(mask)
	if enabled&8 == 0 && !allZero(copyMask[236:240]) {
		return false
	}
	clear(copyMask[236:240])
	set(copyMask[64:], "fte_match_set_misc", "source_port", 0)
	set(copyMask[64:], "fte_match_set_misc", "source_sqn", 0)
	if kind == 2 || kind == 4 {
		set(copyMask[64:], "fte_match_set_misc", "source_eswitch_owner_vhca_id", 0)
	}
	if enabled&2 == 0 && !bytes.Equal(copyMask[64:128], mask[64:128]) {
		return false
	}
	return validMatchMask(copyMask)
}
