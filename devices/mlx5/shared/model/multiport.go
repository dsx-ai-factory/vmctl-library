// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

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

// ConfigureMultiportUplink binds the other BF4 manager's wire. This does not
// advertise multiport unless metadata transport and acknowledged root binding
// are also provided by the native adapter.
func (m *Model) ConfigureMultiportUplink(owner uint16, link MultiportUplink) error {
	if m.enabled || !m.embedded || !m.eswitchManager || m.connectX9 || m.sf != nil ||
		owner != 2+2*uint16(m.plane^1) || link == nil || m.multiportUplink != nil {
		return fmt.Errorf("multiport uplink requires an inactive BF4 manager and its sibling")
	}
	m.multiportOwner, m.multiportUplink = owner, link
	if roots, ok := link.(MultiportRoots); ok {
		roots.SetRootReceiver(m.bindPeerRoot)
	}
	if packets, ok := link.(MultiportPackets); ok {
		packets.SetPacketReceiver(m.receiveMultiportPacket)
	}
	if _, packets := link.(MultiportPackets); packets {
		if _, roots := link.(MultiportRoots); roots {
			m.multiportFDB = multiportBackend{m}
			m.caps = m.maximumCaps()
			set(m.port.context[:], "nic_vport_context", "system_image_guid", get(m.port.context[:], "nic_vport_context", "node_guid"))
		}
	}
	return nil
}

type multiportBackend struct{ m *Model }

func (b multiportBackend) Enable() byte {
	if b.m.multiportUplink == nil || b.m.multiportUplink.Epoch() == 0 {
		return 8
	}
	b.m.multiportEpoch = b.m.multiportUplink.Epoch()
	b.m.multiportGeneration++
	return 0
}
func (b multiportBackend) Disable() byte {
	if b.m.multiportVportLag || b.m.peerRootPinned(b.m.peerRoot) {
		return 6
	}
	b.m.multiportEpoch = 0
	return 0
}

func (m *Model) multiportCommand(in, out []byte) error {
	if !m.enabled || !m.initialized {
		m.resourceFailure(out, 4)
		return nil
	}
	if !m.embedded || !m.eswitchManager || m.sf != nil || m.connectX9 ||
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
			} else if !m.remoteUplinkAvailable(m.multiportOwner) || !m.peerRootPinned(m.peerRoot) {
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
	return m.enabled && m.initialized && m.embedded && m.eswitchManager &&
		owner != 0 && owner == m.multiportOwner && m.multiportState.Active() &&
		m.multiportEpoch != 0 && m.multiportUplink != nil &&
		m.multiportEpoch == m.multiportUplink.Epoch()
}

func (m *Model) resetMultiport() {
	m.pendingPeerCommands = nil
	m.rootReplacement = nil
	m.peerRoot, m.remoteRoot = 0, 0
	m.peerRootEpoch, m.remoteRootEpoch = 0, 0
	m.multiportVportLag = false
	m.multiportState = multiport.State{}
	m.multiportEpoch = 0
}

// ReceiveMultiportUplink is called only by the authenticated native sibling
// channel, with a borrowed frame. Terminal delivery does not re-enter the FDB.
func (m *Model) ReceiveMultiportUplink(frame []byte) {
	if !m.enabled || !m.initialized || !m.embedded || !m.eswitchManager ||
		m.multiportUplink == nil || m.multiportUplink.Epoch() == 0 || !m.uplinkAvailable() ||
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
	if port == uplinkVport {
		if !m.completeMultiportTransport() {
			return m.remoteUplinkAvailable(owner)
		}
		return m.enabled && m.initialized && m.embedded && m.eswitchManager && owner == m.multiportOwner && m.multiportUplink.Epoch() != 0
	}
	_, ok := m.multiportUplink.(MultiportPackets)
	return m.remotePortNumberValid(port) && ok && m.enabled && m.initialized && m.embedded && m.eswitchManager && m.multiportFDB != nil && owner == m.multiportOwner && m.multiportUplink.Epoch() != 0
}
func (m *Model) remoteDestinationEpoch(port uint32) uint64 {
	if (port != uplinkVport || m.completeMultiportTransport()) && m.multiportUplink != nil {
		return m.multiportUplink.Epoch()
	}
	return m.multiportGeneration
}
func (m *Model) transmitMultiportDestination(port uint32, match [512]byte, packet *flowPacket, hops byte) device.SendResult {
	if port == uplinkVport {
		if !m.remoteUplinkAvailable(m.multiportOwner) {
			return device.SendDisconnected
		}
		return m.multiportUplink.Transmit(packet.frame)
	}
	link, ok := m.multiportUplink.(MultiportPackets)
	if !ok || !m.remotePortNumberValid(port) || hops >= multiport.MaxHops {
		return device.SendInvalid
	}
	p := multiport.Packet{Kind: multiport.ManagerPacket, Hops: hops + 1, FlowTag: packet.flowTag, RegisterA: packet.registerA, RegisterB: packet.registerB, TagSet: packet.tagSet, FDBRX: packet.fdbRX, Frame: packet.frame}
	if port != managerVport {
		p.Kind = multiport.VportPacket
		p.Destination = uint16(port)
	}
	copy(p.Misc[:], match[64:128])
	copy(p.Metadata[:], match[208:240])
	return link.TransmitPacket(p)
}
func (m *Model) receiveMultiportPacket(p multiport.Packet) {
	if !m.enabled || !m.initialized || !m.embedded || !m.eswitchManager || m.multiportUplink == nil || m.multiportUplink.Epoch() == 0 || (p.Kind != multiport.ManagerPacket && p.Kind != multiport.FDBPacket && p.Kind != multiport.VportPacket) || p.Hops == 0 || p.Hops > multiport.MaxHops {
		m.stats.Add(statistics.SwitchUnavailable, 1)
		return
	}
	match := packetMatch(p.Frame)
	copy(match[64:128], p.Misc[:])
	copy(match[208:240], p.Metadata[:])
	packet := flowPacket{frame: p.Frame, flowTag: p.FlowTag, registerA: p.RegisterA, registerB: p.RegisterB, tagSet: p.TagSet, fdbRX: p.FDBRX, egressDone: true}
	if p.Kind == multiport.FDBPacket {
		if !m.peerRootPinned(p.Table) || p.RootToken != m.peerRootToken || !m.remoteUplinkAvailable(m.multiportOwner) {
			m.stats.Add(statistics.SwitchUnavailable, 1)
			return
		}
		packet.egressDone = false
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
		packet.egressDone = false
	}
	m.deliverManagedFlow(&flowEntry{destination: destination}, match, &packet, p.Hops)
}

// MultiportRoots exchanges acknowledged references, never peer DMA pointers.
type MultiportRoots interface {
	BindRoot(uint32) *multiport.RootOperation
	SetRootReceiver(func(uint32, uint64) byte)
}

func (m *Model) bindPeerRoot(table uint32, token uint64) byte {
	if !m.remoteUplinkAvailable(m.multiportOwner) {
		return 8
	}
	if table != 0 {
		ft := m.tables[table]
		if ft == nil || ft.kind != 4 || ft.owner != 0 {
			return 5
		}
	}
	m.peerRoot, m.peerRootEpoch, m.peerRootToken = table, m.multiportUplink.Epoch(), token
	return 0
}
func (m *Model) peerRootPinned(table uint32) bool {
	return table != 0 && m.peerRoot == table && m.multiportUplink != nil && m.peerRootEpoch != 0 && m.peerRootEpoch == m.multiportUplink.Epoch()
}
func (m *Model) setRemoteRoot(in, out []byte) error {
	roots, ok := m.multiportUplink.(MultiportRoots)
	owner := binary.BigEndian.Uint16(in[30:32])
	if !ok || !m.embedded || !m.eswitchManager || m.sf != nil || m.connectX9 || len(in) != 64 ||
		!allZero(in[2:16]) || in[16] != 4 || !allZero(in[17:21]) || !allZero(in[24:28]) || in[28] != 0x80 || in[29] != 0 || owner != m.multiportOwner || !allZero(in[32:]) {
		m.resourceFailure(out, 3)
		return nil
	}
	table := binary.BigEndian.Uint32(in[20:24])
	if table == 0 {
		m.resourceFailure(out, 5)
		return nil
	}
	epoch := m.multiportUplink.Epoch()
	operation := roots.BindRoot(table)
	return &command.Pending{Poll: func(output []byte) bool {
		status, done := operation.Result()
		if !done {
			return false
		}
		if status == 0 && (epoch == 0 || epoch != m.multiportUplink.Epoch()) {
			status = 8
		}
		if status != 0 {
			m.resourceFailure(output, status)
		} else {
			m.remoteRoot, m.remoteRootEpoch, m.remoteRootToken = table, epoch, operation.Token()
		}
		return true
	}}
}

func (m *Model) forwardRemoteRoot(match [512]byte, packet *flowPacket, hops byte) {
	link, ok := m.multiportUplink.(MultiportPackets)
	if !ok || m.remoteRootEpoch == 0 || m.remoteRootEpoch != m.multiportUplink.Epoch() || hops >= multiport.MaxHops {
		m.stats.Add(statistics.SwitchUnavailable, 1)
		return
	}
	p := multiport.Packet{Kind: multiport.FDBPacket, Hops: hops + 1, Table: m.remoteRoot, RootToken: m.remoteRootToken, FlowTag: packet.flowTag, RegisterA: packet.registerA, RegisterB: packet.registerB, TagSet: packet.tagSet, FDBRX: packet.fdbRX, Frame: packet.frame}
	copy(p.Misc[:], match[64:128])
	copy(p.Metadata[:], match[208:240])
	if link.TransmitPacket(p) != device.SendQueued {
		m.stats.Add(statistics.SwitchUnavailable, 1)
	}
}

func (m *Model) releaseRemoteRoot(in, out []byte) error {
	roots, ok := m.multiportUplink.(MultiportRoots)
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
	operation := roots.BindRoot(0)
	return &command.Pending{Poll: func(output []byte) bool {
		status, done := operation.Result()
		if !done {
			return false
		}
		// A disconnected incarnation has no surviving table reference to release.
		m.rootReplacement = nil
		if status == 8 && m.remoteRootEpoch != m.multiportUplink.Epoch() {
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
		m.remoteRoot, m.remoteRootEpoch = 0, 0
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
