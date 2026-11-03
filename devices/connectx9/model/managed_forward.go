// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: Apache-2.0
package model

import (
	"bytes"
	"github.com/nvidia-dev/vmctl/pkg/device"
	"github.com/nvidia-dev/vmctl/shared/mlx5/statistics"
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
// destination drops Ethernet; the host RC implementation owns any retries.
// Rules execute only on the ECPF frontend, never by accessing host DMA.
func (m *Model) ForwardManaged() {
	if !m.embedded {
		return
	}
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
}
func (m *Model) forwardManaged(source uint16, sqn uint32, frame []byte) {
	if !m.embedded {
		return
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
	match, allowed, err := m.ingressMatch(source, sqn, frame)
	if err != nil {
		m.tracePacketDrop(err)
	}
	if !allowed {
		m.stats.Add(statistics.SwitchNoMatch, 1)
		return
	}
	// Before a kernel FDB root is installed, retain legacy host/uplink forwarding.
	// Manager queue packets have no implicit legacy destination.
	destination := uint32(uplinkVport)
	if m.fdbRoot == 0 {
		if source == uplinkVport {
			destination = hostVport
		} else if source != hostVport {
			return
		}
	} else {
		packet := &flowPacket{frame: frame}
		evaluation := flowEvaluation{octets: uint64(len(frame))}
		effects := flowWalkEffects{evaluation: &evaluation}
		hit, match, end, err := m.walkPacketFlowResult(m.fdbRoot, match, &effects, packet)
		evaluation.commit()
		frame = packet.frame
		if err != nil {
			m.tracePacketDrop(err)
		}
		if err != nil || end != flowHit || hit == nil || hit.kind != 0 {
			m.stats.Add(statistics.SwitchNoMatch, 1)
			return
		}
		destination = hit.destination
		if destination == managerVport {
			if !m.managerAvailable() {
				return
			}
			if !m.managerC0Pass {
				clear(match[236:240])
			}
			rqn, tag, registerB, packet, _, err := m.steerPacketTagged(match, frame, 0, hit.flowTag)
			if err != nil {
				m.tracePacketDrop(err)
				return
			}
			rq := m.objects[resourceKey{0x908, rqn}]
			if rq == nil || get(rq.context, "rqc", "state") != 1 {
				m.stats.Add(statistics.RXNoQueue, 1)
				return
			}
			if _, err := m.receiveMetadata(rq, packet, tag, registerB); err != nil {
				set(rq.context, "rqc", "state", 3)
				m.tracePacketDrop(err)
			}
			return
		}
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
		output = m.managedUplink
	default:
		return
	}
	if result := transmitResult(output, frame); result != device.SendQueued {
		m.stats.Add(statistics.SwitchUnavailable, 1)
	}
}
func (m *Model) validTableMask(kind byte, enabled uint64, mask []byte) bool {
	if !m.embedded || kind != 0 && kind != 4 && kind != 3 {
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
	if enabled&2 == 0 && !bytes.Equal(copyMask[64:128], mask[64:128]) {
		return false
	}
	return validMatchMask(copyMask)
}
