// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/pcc"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/roce"
	"time"
)

func (b *pccRateBinding) queueProbe(m *Model, qpn uint32, now time.Time) error {
	q := b.flows[qpn]
	if b.closed || q == nil || q != m.rdmaQPs[qpn] || q.retired || q.state != 3 || q.pccTX == nil || q.pccTX.binding != b {
		return dpa.ErrPermission
	}
	route := q.pccTX
	if route.qpn != qpn || route.flowTag != b.flowTags[qpn] || route.cq == nil || m.cqs[route.cqn] != route.cq {
		return dpa.ErrPermission
	}
	index := int(q.context[33])
	if index >= len(m.roceAddresses) {
		return dpa.ErrRange
	}
	dscp, _ := rdmaTrafficClass(q)
	if override, ok := b.priorities[qpn]; ok {
		dscp = override
	}
	path := roce.Packet{SourceMAC: m.port.mac, DSCP: dscp, SourcePort: uint16(qpGet(q.context[:], 0x1d0, 16))}
	copy(path.SourceIP[:], m.roceAddresses[index][12:16])
	copy(path.DestinationMAC[:], q.context[62:68])
	copy(path.DestinationIP[:], q.context[52:56])
	_, err := b.probeWire.Queue(uint64(b.flowTags[qpn]), path, now)
	return err
}

func (b *pccRateBinding) transmitProbes(m *Model, now time.Time) error {
	if m.link == nil {
		return nil
	}
	_, err := b.probeWire.Transmit(now, uint32(now.Sub(m.started).Nanoseconds()), func(flow uint64, frame []byte) bool {
		for qpn, tag := range b.flowTags {
			if uint64(tag) != flow {
				continue
			}
			q := b.flows[qpn]
			if q == nil || q != m.rdmaQPs[qpn] || q.retired || q.state != 3 || q.pccTX == nil || q.pccTX.binding != b || q.pccTX.pending != nil {
				return false
			}
			// This pump runs outside the interpreter lock, so runtime status
			// can be checked before any packet escapes to the link.
			if err := m.pccWorkerReady(b.owner, b.process, q.pccTX.cq, false); err != nil {
				return false
			}
			if !m.link.TryTransmit(frame) {
				return false
			}
			// One TX event per accepted probe is the emulator's coalescing policy.
			// The public RTT_REQ_SENT flag reflects an actual link acceptance.
			q.pccTX.accepted(m, now, len(frame), 1<<2)
			return true
		}
		return false
	})
	return err
}

// UD remains separate from RC QP lookup. Only a live owned outstanding request
// with the exact peer and echoed context can produce a measurement.
func (m *Model) receivePCCProbe(packet roce.Packet, now time.Time) error {
	if packet.DestinationMAC != m.port.mac {
		return nil
	}
	for _, outbox := range m.dpaOutboxes {
		b := outbox.pcc
		if b == nil || b.closed {
			continue
		}
		err := b.probeWire.Receive(packet, now, uint32(now.Sub(m.started).Nanoseconds()), func(result dpa.PCCProbeResult) error {
			return b.publishProbe(m, result)
		})
		switch err {
		case nil, dpa.ErrBusy, dpa.ErrLimit:
			return nil // Received measurement is retained until CQ publication.
		case dpa.ErrPermission, dpa.ErrClosed:
			continue // Foreign, duplicate, expired or untransmitted probe.
		default:
			return err
		}
	}
	// Hardware-style default response service is emulated here; this is not
	// execution of firmware or a software NP process. Restrict it to the
	// enabled PF and a configured local RoCE IPv4 destination.
	if !m.pccReactionPoint || m.sf != nil || packet.SourceMAC == ([6]byte{}) || packet.SourceMAC[0]&1 != 0 || packet.SourceIP == ([4]byte{}) {
		return nil
	}
	local := false
	for _, address := range m.roceAddresses {
		if packet.DestinationIP != ([4]byte{}) && packet.DestinationIP == [4]byte(address[12:16]) {
			local = true
			break
		}
	}
	if !local {
		return nil
	}
	if _, err := pcc.Response(packet, 0, 0, packet.DSCP); err != nil {
		return nil
	}
	if m.pccResponder == nil {
		var err error
		m.pccResponder, err = pcc.NewResponder(256, time.Second)
		if err != nil {
			return err
		}
	}
	return m.pccResponder.Enqueue(packet, now, uint32(now.Sub(m.started).Nanoseconds()))
}
