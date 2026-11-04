// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"encoding/binary"
	"fmt"
	"log"

	"github.com/nvidia-dev/vmctl/devices/mlx5/ib/management"
	"github.com/nvidia-dev/vmctl/devices/mlx5/ib/transport"
)

// validateInfiniBandLoopback uses only local generations. A peer snapshot or
// cable incarnation cannot authorize delivery to a local QP. The decision to
// loop back was captured when the WQE was admitted, like its generation tags.
func (m *Model) validateInfiniBandLoopback(p transport.Packet) error {
	s := &m.ib.sessions
	lid := m.ib.port.Snapshot().LID
	if !p.Local || p.DestinationLID != lid || lid == 0 || lid == 0xffff {
		return ibFailure("InfiniBand local packet address is no longer valid", nil)
	}
	if p.Route.Present && (!m.localInfiniBandGID(p.Route.DestinationGID) || !m.localInfiniBandGID(p.Route.SourceGID)) {
		return ibFailure("InfiniBand local packet GID is no longer assigned to the port", nil)
	}
	if !p.SourceSMA && !m.ib.engine.CanTransmit(p) {
		return ibFailure("InfiniBand local transmitter is no longer ready", nil)
	}
	sourceOK := p.SourceGeneration >= 2 && s.local[p.SourceQPN] == p.SourceGeneration
	if p.SourceSMA {
		sourceOK = p.SourceQPN == 0 && p.SourceGeneration == 1 && p.Opcode == transport.OpUDSendOnly && len(p.Payload) == management.MADSize && p.Payload[3]&0x80 != 0
	}
	destinationOK := p.DestinationGeneration >= 2 && s.local[p.DestinationQPN] == p.DestinationGeneration
	if p.DestinationGeneration == 1 {
		destinationOK = isInfiniBandSMPRequest(p)
	}
	if !sourceOK || !destinationOK {
		return ibFailure("stale InfiniBand local QP packet", fmt.Errorf("source QP %d generation %d destination QP %d generation %d", p.SourceQPN, p.SourceGeneration, p.DestinationQPN, p.DestinationGeneration))
	}
	if q := m.ib.qps[p.DestinationQPN]; q != nil && q.config.Type != transport.UD {
		if q.config.DestinationQPN != p.SourceQPN || s.localBound[p.DestinationQPN] != 0 && s.localBound[p.DestinationQPN] != p.SourceGeneration {
			return ibFailure("InfiniBand local connected peer does not match", nil)
		}
		s.localBound[p.DestinationQPN] = p.SourceGeneration
		delete(s.bound, p.DestinationQPN)
	}
	return nil
}

// Drain a bounded amount on the frontend, including local RC replies. This
// deliberately runs before cable output and works with no remote snapshot.
func (m *Model) drainInfiniBandLoopback() error {
	for budget := 0; budget < 64; budget++ {
		var p transport.Packet
		if len(m.ib.localSMP) != 0 {
			p = m.ib.localSMP[0]
			m.ib.localSMP[0] = transport.Packet{}
			m.ib.localSMP = m.ib.localSMP[1:]
		} else {
			var ok bool
			p, ok = m.ib.engine.NextLocalPacket()
			if !ok {
				break
			}
		}
		wire, err := transport.Marshal(p)
		if err != nil {
			return err
		}
		m.recordInfiniBandPacket(true, len(wire), false)
		if err := m.validateInfiniBandLoopback(p); err != nil {
			m.recordInfiniBandPacket(false, len(wire), true)
			log.Printf("warning: %v", err)
			continue
		}
		m.recordInfiniBandPacket(false, len(wire), false)
		if isInfiniBandSMPRequest(p) && !(binary.BigEndian.Uint16(p.Payload[16:18]) == management.AttrSMInfo && m.ib.port.Snapshot().SMEnabled) {
			if err := m.receiveInfiniBandSMP(p); err != nil {
				return err
			}
			continue
		}
		if p.DestinationQPN > 1 && m.ib.port.Snapshot().State != management.StateActive {
			continue
		}
		if err := m.ib.engine.Receive(p); err != nil {
			m.recordInfiniBandPacket(false, len(wire), true)
			log.Printf("warning: %v", err)
		}
	}
	return nil
}
