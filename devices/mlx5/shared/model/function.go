// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"fmt"
	"github.com/NVIDIA/vmctl/pkg/device"
)

// ConfigureHostMAC sets the paired physical slot's factory identity before probe.
// It grants no access to the host frontend's DMA, current capabilities or queues.
func (m *Model) ConfigureHostMAC(mac [6]byte) error {
	if !m.embedded || m.enabled || mac == [6]byte{} || mac[0]&1 != 0 {
		return fmt.Errorf("invalid or late host factory MAC configuration")
	}
	m.hostFactoryMAC = mac
	return nil
}

// ConfigurePlane selects an immutable physical uplink before driver probe.
// Each frontend still has one local port and owns only its own DMA/resources.
func (m *Model) ConfigurePlane(plane uint8) error {
	if m.enabled || plane > 3 || (!m.connectX9 && plane > 1) {
		return fmt.Errorf("invalid or late plane configuration")
	}
	m.plane = plane
	m.caps = m.maximumCaps()
	return nil
}

// ConfigureFunction installs immutable PCI-role/identity before probe. The ECPF
// owns host-HCA enable and vport policy; full manager discovery is opt-in.
// The supplied gate callback must be nonblocking and must not access peer DMA.
func (m *Model) ConfigureFunction(embedded, managed bool, guid uint64, gate func(bool)) {
	if m.enabled {
		return
	}
	m.embedded, m.managedHost, m.deviceGUID, m.hostGate = embedded, managed && !embedded, guid, gate
	m.hostEnabled = !managed && !embedded
	m.hostAdmin = 2
	m.caps = m.maximumCaps()
	m.initPort()
}

// setHostGate keeps firmware inventory and the published host policy together.
func (m *Model) setHostGate(enabled bool) {
	changed := m.hostEnabled != enabled
	m.hostEnabled = enabled
	if m.hostGate != nil {
		m.hostGate(enabled)
	}
	if changed && m.embedded {
		m.queueManagementEvent(&m.functionChangePending, 0x0e)
	}
}

func (m *Model) SetHostEnabled(enabled bool) error {
	wasUp := m.linkUp()
	m.hostEnabled = enabled
	return m.notifyPortChange(wasUp)
}
func (m *Model) functionAvailable() bool {
	if m.parent != nil && m.sf == nil {
		index := m.function - 1
		return m.parent.functionAvailable() && m.parent.enabled && index < m.parent.vfLimit && m.parent.vfEnabled[index] && m.parent.vfs[index] == m
	}

	if m.sf != nil {
		return m.sf.Value >= sfActive && m.parent.initialized
	}
	return !m.managedHost || m.hostEnabled
}

// Both HCA grant and vport policy gate Ethernet and RDMA transport, including
// retransmits and ACKs. Neither redirects guest DMA or changes RC recovery.
type functionLink struct {
	m    *Model
	link PacketLink
}

func (l *functionLink) TryTransmit(b []byte) bool {
	return l.m.transportAvailable() && l.link.TryTransmit(b)
}
func (l *functionLink) TransmitResult(b []byte) device.SendResult {
	if !l.m.transportAvailable() {
		return device.SendDisconnected
	}
	return transmitResult(l.link, b)
}
func (l *functionLink) TryReceive() ([]byte, bool) {
	if !l.m.transportAvailable() {
		return nil, false
	}
	return l.link.TryReceive()
}
func (l *functionLink) Discard() {
	if d, ok := l.link.(interface{ Discard() }); ok {
		d.Discard()
	}
}
func (l *functionLink) SetReceiveReady(f func() bool) {
	if g, ok := l.link.(interface{ SetReceiveReady(func() bool) }); ok {
		g.SetReceiveReady(f)
	}
}

// ConfigureESwitchManager opts the ECPF into stock switchdev discovery before
// probe. Hosts never acquire management capabilities. Configuration survives
// reset; host grants and installed forwarding rules do not.
func (m *Model) ConfigureESwitchManager(enabled bool) {
	if m.enabled {
		return
	}
	m.eswitchManager = m.canManageBoard() && enabled
	if m.connectX9 {
		m.eswitchManager = m.embedded && enabled
	}
	m.caps = m.maximumCaps()
}
