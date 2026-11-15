// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package model

import (
	"encoding/binary"
	"fmt"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/command"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/multiport"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/statistics"
	"github.com/NVIDIA/vmctl/pkg/device"
)

// MultiportUplink is an authenticated sibling-manager transport. Epoch is zero
// while disconnected and must change whenever the sibling resets/reconnects.
// Transmit borrows frame until it returns and sends only to that sibling's wire.
// It must not enter this model recursively or access another function's DMA.
type MultiportUplink interface {
	Epoch() uint64
	Transmit([]byte) device.SendResult
}

// ConfigureMultiportUplink binds one sibling before HCA enablement. Capabilities
// become visible only when every expected peer has the complete transport.
func (m *Model) ConfigureMultiportUplink(owner uint16, link MultiportUplink) error {
	count := uint16(m.multiportPortCount())
	if m.multiportForward != nil || m.multiport != nil || m.enabled || !m.embedded || !m.eswitchManager || m.sf != nil || owner < 2 || owner%2 != 0 || owner > 2*count || owner == 2+2*uint16(m.plane) || link == nil || m.multiportPeerFor(owner) != nil {
		return fmt.Errorf("multiport uplink requires an inactive manager and a distinct in-device peer")
	}
	peer := &m.multiportPeer
	if peer.multiportUplink != nil {
		peer = &multiportPeer{}
		m.multiportOthers[owner/2-1] = peer
	}
	peer.multiportOwner, peer.multiportUplink = owner, link
	if roots, ok := link.(MultiportRoots); ok {
		roots.SetRootReceiver(func(table uint32, token uint64) byte { return m.bindPeerRootFrom(owner, table, token) })
	}
	if packets, ok := link.(MultiportPackets); ok {
		packets.SetPacketReceiver(func(p multiport.Packet) { m.receiveMultiportPacketFrom(owner, p) })
	}
	complete := true
	for i := uint16(0); i < count; i++ {
		if i == uint16(m.plane) {
			continue
		}
		p := m.multiportPeerFor(2 + 2*i)
		if p == nil {
			complete = false
			continue
		}
		_, packets := p.multiportUplink.(MultiportPackets)
		_, roots := p.multiportUplink.(MultiportRoots)
		complete = complete && packets && roots
	}
	if complete {
		m.multiportFDB = multiportBackend{m}
		set(m.port.context[:], "nic_vport_context", "system_image_guid", get(m.port.context[:], "nic_vport_context", "node_guid"))
	}
	m.caps = m.maximumCaps()
	return nil
}

func (m *Model) multiportPortCount() uint8 {
	if m.connectX9 {
		return 4
	}
	return 2
}
func (m *Model) multiportPeerFor(owner uint16) *multiportPeer {
	if m.multiportUplink != nil && owner == m.multiportOwner {
		return &m.multiportPeer
	}
	if owner < 2 || owner%2 != 0 || owner > 8 {
		return nil
	}
	return m.multiportOthers[owner/2-1]
}
func (m *Model) multiportPeers() []*multiportPeer {
	peers := []*multiportPeer{}
	if m.multiportUplink != nil {
		peers = append(peers, &m.multiportPeer)
	}
	for _, p := range m.multiportOthers {
		if p != nil {
			peers = append(peers, p)
		}
	}
	return peers
}

type multiportBackend struct{ m *Model }

func (b multiportBackend) Enable() byte {
	peers := b.m.multiportPeers()
	if len(peers) != int(b.m.multiportPortCount())-1 {
		return 8
	}
	for _, p := range peers {
		if p.multiportUplink.Epoch() == 0 {
			return 8
		}
	}
	for _, p := range peers {
		p.multiportEpoch = p.multiportUplink.Epoch()
	}
	b.m.multiportGeneration++
	return 0
}
func (b multiportBackend) Disable() byte {
	if b.m.multiportVportLag || b.m.anyPeerRootPinned() {
		return 6
	}
	for _, p := range b.m.multiportPeers() {
		p.multiportEpoch = 0
	}
	return 0
}
func (m *Model) anyPeerRootPinned() bool {
	for _, p := range m.multiportPeers() {
		if m.peerRootPinnedFrom(p, p.peerRoot) {
			return true
		}
	}
	return false
}

func (m *Model) multiportCommand(in, out []byte) error {
	if !m.enabled || !m.initialized {
		m.resourceFailure(out, 4)
		return nil
	}
	if !m.embedded || !m.eswitchManager || m.sf != nil ||
		binary.BigEndian.Uint16(in[2:4]) != 0 || m.multiportUplink == nil || m.multiportFDB == nil {
		m.resourceFailure(out, 2)
		return nil
	}
	if op := binary.BigEndian.Uint16(in); op == 0x844 || op == 0x845 {
		if len(in) != 16 || !allZero(in[2:]) {
			m.resourceFailure(out, 3)
		} else if op == 0x844 {
			if m.multiportVportLag {
				m.resourceFailure(out, 9)
			} else if !m.multiportState.Active() || !m.anyPeerRootPinned() {
				m.resourceFailure(out, 8)
			} else {
				m.multiportVportLag = true
			}
		} else if !m.multiportVportLag {
			m.resourceFailure(out, 9)
		} else {
			for _, ft := range m.tables {
				if ft.lagDemux {
					m.resourceFailure(out, 6)
					return nil
				}
			}
			m.multiportVportLag = false
		}
		return nil
	}
	if status := m.multiportState.Command(in, out, m.multiportFDB); status != 0 {
		m.resourceFailure(out, status)
	}
	return nil
}

func (m *Model) remoteUplinkAvailable(owner uint16) bool {
	p := m.multiportPeerFor(owner)
	return p != nil && m.enabled && m.initialized && m.embedded && m.eswitchManager && m.multiportState.Active() && p.multiportEpoch != 0 && p.multiportEpoch == p.multiportUplink.Epoch()
}

func (m *Model) resetMultiport() {
	m.pendingPeerCommands = nil
	m.remoteRootPending = false
	m.rootReplacement = nil
	m.remoteRoot, m.remoteRootEpoch, m.remoteRootOwner = 0, 0, 0
	for _, p := range m.multiportPeers() {
		p.peerRoot, p.peerRootEpoch, p.peerRootToken, p.multiportEpoch = 0, 0, 0, 0
	}
	m.multiportVportLag = false
	m.multiportState = multiport.State{}
	m.multiportEpoch = 0
}

// ReceiveMultiportUplink is called only by the authenticated native sibling
// channel, with a borrowed frame. Terminal delivery does not re-enter the FDB.
func (m *Model) ReceiveMultiportUplink(frame []byte) {
	m.ReceiveMultiportUplinkFrom(m.multiportOwner, frame)
}

// ReceiveMultiportUplinkFrom validates the authenticated sender session.
func (m *Model) ReceiveMultiportUplinkFrom(owner uint16, frame []byte) {
	peer := m.multiportPeerFor(owner)
	if !m.enabled || !m.initialized || !m.embedded || !m.eswitchManager ||
		peer == nil || peer.multiportUplink.Epoch() == 0 || !m.uplinkAvailable() ||
		transmitResult(m.managedUplink, frame) != device.SendQueued {
		m.stats.Add(statistics.SwitchUnavailable, 1)
	}
}

// MultiportPackets extends the terminal wire with metadata-preserving delivery.
type MultiportPackets interface {
	TransmitPacket(multiport.Packet) device.SendResult
	SetPacketReceiver(func(multiport.Packet))
}

// Peer-manager miss rules are installed while the two switches are paired,
// before CREATE_LAG. Their lifetime is the authenticated peer session, not LAG.
func (m *Model) validRemoteDestination(port uint32, owner uint16) bool {
	p := m.multiportPeerFor(owner)
	if p == nil || !m.enabled || !m.initialized || !m.embedded || !m.eswitchManager {
		return false
	}
	if port == uplinkVport && !m.completeMultiportTransport() {
		return m.remoteUplinkAvailable(owner)
	}
	_, packets := p.multiportUplink.(MultiportPackets)
	return (port == uplinkVport || m.remotePortNumberValid(port) && packets) && m.multiportFDB != nil && p.multiportUplink.Epoch() != 0
}
func (m *Model) remoteDestinationEpoch(port uint32, owners ...uint16) uint64 {
	owner := m.multiportOwner
	if len(owners) != 0 {
		owner = owners[0]
	}
	p := m.multiportPeerFor(owner)
	if p == nil {
		return 0
	}
	if port != uplinkVport || m.completeMultiportTransport() {
		return p.multiportUplink.Epoch()
	}
	return m.multiportGeneration
}
func (m *Model) transmitMultiportDestination(owner uint16, port uint32, match [512]byte, packet *flowPacket, hops byte) device.SendResult {
	peer := m.multiportPeerFor(owner)
	if peer == nil {
		return device.SendDisconnected
	}
	if port == uplinkVport {
		if !m.remoteUplinkAvailable(owner) {
			return device.SendDisconnected
		}
		return peer.multiportUplink.Transmit(packet.frame)
	}
	link, ok := peer.multiportUplink.(MultiportPackets)
	if !ok || !m.remotePortNumberValid(port) || hops >= multiport.MaxHops {
		return device.SendInvalid
	}
	p := multiport.Packet{Kind: multiport.ManagerPacket, Hops: hops + 1, FlowTag: packet.flowTag, RegisterA: packet.registerA, RegisterB: packet.registerB, TagSet: packet.tagSet, FDBRX: packet.fdbRX, FDBTX: packet.fdbTX, Frame: packet.frame}
	if port != managerVport {
		p.Kind = multiport.VportPacket
		p.Destination = uint16(port)
	}
	copy(p.Misc[:], match[64:128])
	copy(p.Metadata[:], match[208:240])
	return link.TransmitPacket(p)
}
func (m *Model) receiveMultiportPacket(p multiport.Packet) {
	m.receiveMultiportPacketFrom(m.multiportOwner, p)
}
func (m *Model) receiveMultiportPacketFrom(owner uint16, p multiport.Packet) {
	peer := m.multiportPeerFor(owner)
	if peer == nil {
		m.stats.Add(statistics.SwitchUnavailable, 1)
		return
	}
	if !m.enabled || !m.initialized || !m.embedded || !m.eswitchManager || peer.multiportUplink.Epoch() == 0 || (p.Kind != multiport.ManagerPacket && p.Kind != multiport.FDBPacket && p.Kind != multiport.VportPacket) || p.Hops == 0 || p.Hops > multiport.MaxHops {
		m.stats.Add(statistics.SwitchUnavailable, 1)
		return
	}
	match := packetMatch(p.Frame)
	copy(match[64:128], p.Misc[:])
	copy(match[208:240], p.Metadata[:])
	packet := flowPacket{frame: p.Frame, flowTag: p.FlowTag, registerA: p.RegisterA, registerB: p.RegisterB, tagSet: p.TagSet, fdbRX: p.FDBRX, fdbTX: p.FDBTX, egressHandled: true}
	if p.Kind == multiport.FDBPacket {
		if !m.peerRootPinnedFrom(peer, p.Table) || p.RootToken != peer.peerRootToken || !m.remoteUplinkAvailable(owner) {
			m.stats.Add(statistics.SwitchUnavailable, 1)
			return
		}
		packet.egressHandled = false
		budget := 64
		packet.budget = &budget
		m.forwardManagedTable(p.Table, match, &packet, p.Hops)
		return
	}
	destination := uint32(managerVport)
	if p.Kind == multiport.VportPacket {
		destination = uint32(p.Destination)
		if !m.remotePortNumberValid(destination) {
			m.stats.Add(statistics.SwitchUnavailable, 1)
			return
		}
		packet.egressHandled = false
	}
	m.deliverManagedFlow(&flowEntry{destination: destination}, match, &packet, p.Hops)
}

// MultiportRoots exchanges acknowledged references, never peer DMA pointers.
type MultiportRoots interface {
	BindRoot(uint32) *multiport.RootOperation
	SetRootReceiver(func(uint32, uint64) byte)
}

func (m *Model) bindPeerRoot(table uint32, token uint64) byte {
	return m.bindPeerRootFrom(m.multiportOwner, table, token)
}
func (m *Model) bindPeerRootFrom(owner uint16, table uint32, token uint64) byte {
	p := m.multiportPeerFor(owner)
	if !m.remoteUplinkAvailable(owner) {
		return 8
	}
	if table != 0 {
		ft := m.tables[table]
		if ft == nil || ft.kind != 4 || ft.owner != 0 {
			return 5
		}
	}
	p.peerRoot, p.peerRootEpoch, p.peerRootToken = table, p.multiportUplink.Epoch(), token
	return 0
}
func (m *Model) peerRootPinnedFrom(p *multiportPeer, table uint32) bool {
	return p != nil && table != 0 && p.peerRoot == table && p.peerRootEpoch != 0 && p.peerRootEpoch == p.multiportUplink.Epoch()
}
func (m *Model) peerRootPinned(table uint32) bool {
	for _, p := range m.multiportPeers() {
		if m.peerRootPinnedFrom(p, table) {
			return true
		}
	}
	return false
}
func (m *Model) setRemoteRoot(in, out []byte) error {
	owner := binary.BigEndian.Uint16(in[30:32])
	peer := m.multiportPeerFor(owner)
	if peer == nil {
		m.resourceFailure(out, 3)
		return nil
	}
	roots, ok := peer.multiportUplink.(MultiportRoots)
	if !ok || !m.embedded || !m.eswitchManager || m.sf != nil || len(in) != 64 ||
		!allZero(in[2:16]) || in[16] != 4 || !allZero(in[17:21]) || !allZero(in[24:28]) || in[28] != 0x80 || in[29] != 0 || !allZero(in[32:]) {
		m.resourceFailure(out, 3)
		return nil
	}
	if m.remoteRoot != 0 && m.remoteRootOwner != owner {
		m.resourceFailure(out, 6)
		return nil
	}
	table := binary.BigEndian.Uint32(in[20:24])
	if table == 0 {
		m.resourceFailure(out, 5)
		return nil
	}
	epoch := peer.multiportUplink.Epoch()
	m.remoteRootPending = true
	operation := roots.BindRoot(table)
	return &command.Pending{Poll: func(output []byte) bool {
		status, done := operation.Result()
		if !done {
			return false
		}
		m.remoteRootPending = false
		if status == 0 && (epoch == 0 || epoch != peer.multiportUplink.Epoch()) {
			status = 8
		}
		if status != 0 {
			m.resourceFailure(output, status)
		} else {
			m.remoteRoot, m.remoteRootEpoch, m.remoteRootToken, m.remoteRootOwner = table, epoch, operation.Token(), owner
		}
		return true
	}}
}

func (m *Model) forwardRemoteRoot(match [512]byte, packet *flowPacket, hops byte) {
	peer := m.multiportPeerFor(m.remoteRootOwner)
	if peer == nil {
		m.stats.Add(statistics.SwitchUnavailable, 1)
		return
	}
	link, ok := peer.multiportUplink.(MultiportPackets)
	if !ok || m.remoteRootEpoch == 0 || m.remoteRootEpoch != peer.multiportUplink.Epoch() || hops >= multiport.MaxHops {
		m.stats.Add(statistics.SwitchUnavailable, 1)
		return
	}
	p := multiport.Packet{Kind: multiport.FDBPacket, Hops: hops + 1, Table: m.remoteRoot, RootToken: m.remoteRootToken, FlowTag: packet.flowTag, RegisterA: packet.registerA, RegisterB: packet.registerB, TagSet: packet.tagSet, FDBRX: packet.fdbRX, FDBTX: packet.fdbTX, Frame: packet.frame}
	copy(p.Misc[:], match[64:128])
	copy(p.Metadata[:], match[208:240])
	if link.TransmitPacket(p) != device.SendQueued {
		m.stats.Add(statistics.SwitchUnavailable, 1)
	}
}

func (m *Model) releaseRemoteRoot(in, out []byte) error {
	peer := m.multiportPeerFor(m.remoteRootOwner)
	if peer == nil {
		m.resourceFailure(out, 3)
		return nil
	}
	roots, ok := peer.multiportUplink.(MultiportRoots)
	if !ok {
		m.resourceFailure(out, 3)
		return nil
	}
	// Validate the replacement before releasing the old peer reference.
	id := binary.BigEndian.Uint32(in[20:24]) & 0xffffff
	mod := binary.BigEndian.Uint16(in[6:8])
	if !allZero(in[2:6]) || mod > 1 || !allZero(in[8:16]) || in[16] != 4 || !allZero(in[17:21]) || len(in) != 64 || !allZero(in[24:]) {
		m.resourceFailure(out, 3)
		return nil
	}
	if mod == 0 {
		ft := m.tables[id]
		if ft == nil || ft.owner != 0 || ft.kind != 4 {
			m.resourceFailure(out, 5)
			return nil
		}
	}
	replacement := m.tables[id]
	if m.rootReplacement != nil {
		m.resourceFailure(out, 6)
		return nil
	}
	m.rootReplacement = replacement
	m.remoteRootPending = true
	operation := roots.BindRoot(0)
	return &command.Pending{Poll: func(output []byte) bool {
		status, done := operation.Result()
		if !done {
			return false
		}
		m.remoteRootPending = false
		// A disconnected incarnation has no surviving table reference to release.
		m.rootReplacement = nil
		if status == 8 && m.remoteRootEpoch != peer.multiportUplink.Epoch() {
			status = 0
		}
		if status != 0 {
			m.resourceFailure(output, status)
			return true
		}
		if mod == 0 {
			ft := m.tables[id]
			if ft == nil || ft != replacement || ft.owner != 0 || ft.kind != 4 {
				m.resourceFailure(output, 5)
				return true
			}
		}
		m.remoteRoot, m.remoteRootEpoch, m.remoteRootOwner = 0, 0, 0
		m.fdbRoot = id
		if mod == 1 {
			m.fdbRoot = 0
		}
		return true
	}}
}

// Both functions share the native device's configured VF/SF geometry. A rule
// may name an unallocated port; actual receive still requires live local state.
func (m *Model) remotePortNumberValid(port uint32) bool {
	return port == hostVport || port == managerVport || port > 0 && port <= uint32(m.hostVFMax) || port >= SFBaseID && port < SFBaseID+uint32(m.SFGeometry().Count)
}

func (m *Model) completeMultiportTransport() bool {
	_, packets := m.multiportUplink.(MultiportPackets)
	_, roots := m.multiportUplink.(MultiportRoots)
	return packets && roots && m.multiportFDB != nil
}
