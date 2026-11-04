// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/nvidia-dev/vmctl/devices/mlx5/ib/management"
	"github.com/nvidia-dev/vmctl/devices/mlx5/ib/transport"
)

// The authenticated cable has its own attachment epoch. Within that epoch,
// these private envelopes distinguish QP lifetimes even when QPN and PSN are
// reused. They are not physical InfiniBand headers. A bounded full snapshot
// avoids retaining tombstones for every QP ever created.
const ibSessionHeader = 40
const ibSessionMagic = "VMIBQP01"
const ibSessionSnapshot = 1
const ibSessionData = 2
const ibSessionMaxQPs = infiniBandMaxQPs

type infiniBandSessions struct {
	sequence     uint64
	peerSequence uint64
	local, peer  map[uint32]uint64
	bound        map[uint32]uint64
	localBound   map[uint32]uint64
	waiting      map[uint32]time.Time
	dirty        bool
	lastSnapshot time.Time
}

func newInfiniBandSessions() infiniBandSessions {
	return infiniBandSessions{sequence: 1, local: make(map[uint32]uint64), peer: make(map[uint32]uint64), bound: make(map[uint32]uint64), localBound: make(map[uint32]uint64), waiting: make(map[uint32]time.Time), dirty: true}
}

func (s *infiniBandSessions) canAdvance() error {
	if s.sequence == math.MaxUint64 {
		return ibFailure("InfiniBand QP generation space is exhausted", nil)
	}
	return nil
}

// Call only after canAdvance and a successful firmware operation.
func (m *Model) advanceInfiniBandSession(qpn uint32, alive bool) {
	s := &m.ib.sessions
	s.sequence++
	delete(s.bound, qpn)
	delete(s.localBound, qpn)
	delete(s.waiting, qpn)
	if c := m.ib.completion; c != nil && c.QPN == qpn {
		m.ib.completion = nil
	}
	if alive {
		s.local[qpn] = s.sequence
	} else {
		delete(s.local, qpn)
	}
	s.dirty = true
	// An already serialized packet must never be rebound to the new lifetime.
	if d := m.ib.pending; len(d) >= ibSessionHeader && d[8] == ibSessionData && binary.BigEndian.Uint32(d[12:16]) == qpn && d[9]&1 == 0 {
		m.ib.pending = nil
	}
}

func (s *infiniBandSessions) reconnect() {
	clear(s.peer)
	clear(s.bound)
	clear(s.localBound)
	clear(s.waiting)
	s.peerSequence = 0
	s.dirty = true
}

func (s *infiniBandSessions) snapshot() []byte {
	keys := make([]uint32, 0, len(s.local))
	for qpn := range s.local {
		keys = append(keys, qpn)
	}
	slices.Sort(keys)
	b := make([]byte, ibSessionHeader+12*len(keys))
	copy(b, ibSessionMagic)
	b[8] = ibSessionSnapshot
	binary.BigEndian.PutUint64(b[20:28], s.sequence)
	binary.BigEndian.PutUint16(b[36:38], uint16(len(b)-ibSessionHeader))
	for i, qpn := range keys {
		at := ibSessionHeader + 12*i
		binary.BigEndian.PutUint32(b[at:at+4], qpn)
		binary.BigEndian.PutUint64(b[at+4:at+12], s.local[qpn])
	}
	s.dirty = false
	s.lastSnapshot = time.Now()
	return b
}

func isInfiniBandSMPRequest(p transport.Packet) bool {
	return p.Opcode == transport.OpUDSendOnly && p.DestinationQPN == 0 && len(p.Payload) == management.MADSize && p.Payload[3]&0x80 == 0 &&
		(p.Payload[1] == management.ClassDirectedRoute || p.Payload[1] == management.ClassLIDRouted)
}

func marshalInfiniBandSession(p transport.Packet) ([]byte, error) {
	payload, err := transport.Marshal(p)
	if err != nil {
		return nil, err
	}
	b := make([]byte, ibSessionHeader+len(payload))
	copy(b, ibSessionMagic)
	b[8] = ibSessionData
	if p.SourceSMA {
		b[9] |= 1
	}
	if p.DestinationQPN == 0 && p.DestinationGeneration == 1 {
		b[9] |= 2
	}
	binary.BigEndian.PutUint32(b[12:16], p.SourceQPN)
	binary.BigEndian.PutUint32(b[16:20], p.DestinationQPN)
	binary.BigEndian.PutUint64(b[20:28], p.SourceGeneration)
	binary.BigEndian.PutUint64(b[28:36], p.DestinationGeneration)
	binary.BigEndian.PutUint16(b[36:38], uint16(len(payload)))
	copy(b[ibSessionHeader:], payload)
	return b, nil
}

// receiveInfiniBandSession consumes snapshots and returns data only after both
// lifetimes match. All checks precede engine access or guest DMA.
func (m *Model) receiveInfiniBandSession(b []byte) (transport.Packet, bool, error) {
	var zero transport.Packet
	if len(b) < ibSessionHeader || string(b[:8]) != ibSessionMagic || !allZero(b[10:12]) || !allZero(b[38:40]) || int(binary.BigEndian.Uint16(b[36:38])) != len(b)-ibSessionHeader {
		return zero, false, ibFailure("invalid InfiniBand QP session envelope", nil)
	}
	s := &m.ib.sessions
	if b[8] == ibSessionSnapshot {
		sequence := binary.BigEndian.Uint64(b[20:28])
		payload := b[ibSessionHeader:]
		if b[9] != 0 || !allZero(b[12:20]) || !allZero(b[28:36]) || sequence == 0 || len(payload)%12 != 0 || len(payload)/12 > ibSessionMaxQPs {
			return zero, false, ibFailure("invalid InfiniBand QP generation snapshot", nil)
		}
		if sequence <= s.peerSequence {
			return zero, false, nil
		}
		next := make(map[uint32]uint64, len(payload)/12)
		for at := 0; at < len(payload); at += 12 {
			qpn, generation := binary.BigEndian.Uint32(payload[at:at+4]), binary.BigEndian.Uint64(payload[at+4:at+12])
			if qpn > transport.PSNMask || generation < 2 || generation > sequence || next[qpn] != 0 {
				return zero, false, ibFailure("invalid InfiniBand QP snapshot entry", fmt.Errorf("QP %d generation %d sequence %d", qpn, generation, sequence))
			}
			next[qpn] = generation
		}
		// Only a connected QP bound to the retired peer lifetime is affected.
		// UD and unrelated RC QPs continue operating.
		ids := make([]uint32, 0, len(m.ib.qps))
		for id := range m.ib.qps {
			ids = append(ids, id)
		}
		slices.Sort(ids)
		for _, id := range ids {
			q := m.ib.qps[id]
			old := s.peer[q.config.DestinationQPN]
			if q.config.Type != transport.UD && q.config.State >= transport.RTR && q.config.State != transport.Error && old != 0 && s.bound[id] == old && old != next[q.config.DestinationQPN] {
				if err := m.failInfiniBandQP(q, ibFailure("InfiniBand connected peer QP lifetime changed", fmt.Errorf("local QP %d peer QP %d", id, q.config.DestinationQPN))); err != nil {
					return zero, false, err
				}
			}
		}
		s.peer, s.peerSequence = next, sequence
		return zero, false, nil
	}
	if b[8] != ibSessionData || b[9]&^byte(3) != 0 {
		return zero, false, ibFailure("unsupported InfiniBand QP session frame", nil)
	}
	p, err := transport.Parse(b[ibSessionHeader:])
	if err != nil {
		return zero, false, err
	}
	if p.Route.Present && !m.localInfiniBandGID(p.Route.DestinationGID) {
		return zero, false, ibFailure("InfiniBand cable destination GID does not match the port", nil)
	}
	source, destination := binary.BigEndian.Uint32(b[12:16]), binary.BigEndian.Uint32(b[16:20])
	if source > transport.PSNMask || destination != p.DestinationQPN || p.Opcode == transport.OpUDSendOnly && p.SourceQPN != source {
		return zero, false, ibFailure("InfiniBand QP session address does not match its packet", nil)
	}
	p.SourceQPN = source
	p.SourceGeneration, p.DestinationGeneration = binary.BigEndian.Uint64(b[20:28]), binary.BigEndian.Uint64(b[28:36])
	p.SourceSMA = b[9]&1 != 0
	sourceOK := p.SourceGeneration >= 2 && s.peer[source] == p.SourceGeneration
	if p.SourceSMA {
		sourceOK = source == 0 && p.SourceGeneration == 1 && p.Opcode == transport.OpUDSendOnly && len(p.Payload) == management.MADSize && p.Payload[3]&0x80 != 0
	}
	destinationOK := p.DestinationGeneration >= 2 && s.local[destination] == p.DestinationGeneration
	if b[9]&2 != 0 {
		destinationOK = p.DestinationGeneration == 1 && isInfiniBandSMPRequest(p)
	}
	if !sourceOK || !destinationOK {
		return zero, false, ibFailure("stale InfiniBand QP session packet", fmt.Errorf("source QP %d generation %d destination QP %d generation %d", source, p.SourceGeneration, destination, p.DestinationGeneration))
	}
	if q := m.ib.qps[destination]; q != nil && q.config.Type != transport.UD && q.config.DestinationQPN != source {
		return zero, false, ibFailure("InfiniBand connected source QP does not match", fmt.Errorf("expected %d actual %d", q.config.DestinationQPN, source))
	}
	if q := m.ib.qps[destination]; q != nil && q.config.Type != transport.UD {
		if q.config.Route.Present && m.localInfiniBandGID(q.config.Route.DestinationGID) || !q.config.Route.Present && q.config.DestinationLID == m.ib.port.Snapshot().LID {
			return zero, false, ibFailure("InfiniBand cable packet addressed to a local connection", nil)
		}
		if s.bound[destination] != 0 && s.bound[destination] != p.SourceGeneration {
			return zero, false, ibFailure("InfiniBand connected peer generation does not match", nil)
		}
		s.bound[destination] = p.SourceGeneration
	}
	return p, true, nil
}

func (m *Model) currentInfiniBandSession(b []byte) bool {
	if len(b) < ibSessionHeader {
		return false
	}
	if b[8] == ibSessionSnapshot {
		return true
	}
	if len(b) < ibSessionHeader+20 {
		return false
	}
	s := &m.ib.sessions
	source, destination := binary.BigEndian.Uint32(b[12:16]), binary.BigEndian.Uint32(b[16:20])
	sg, dg := binary.BigEndian.Uint64(b[20:28]), binary.BigEndian.Uint64(b[28:36])
	if b[9]&1 == 0 {
		header := ibSessionHeader + 8
		if b[ibSessionHeader+1]&15 == 3 {
			header += 40
		}
		if len(b) < header+12 {
			return false
		}
		if header == ibSessionHeader+48 {
			var sourceGID [16]byte
			copy(sourceGID[:], b[ibSessionHeader+16:ibSessionHeader+32])
			if !m.localInfiniBandGID(sourceGID) {
				return false
			}
		}
		p := transport.Packet{SourceQPN: source, Opcode: b[header]}
		if p.Opcode == transport.OpACK && len(b) >= header+16 {
			p.Syndrome = b[header+12]
		}
		if !m.ib.engine.CanTransmit(p) {
			return false
		}
	}
	return (b[9]&1 != 0 && source == 0 && sg == 1 || sg >= 2 && s.local[source] == sg) &&
		(b[9]&2 != 0 && destination == 0 && dg == 1 || dg >= 2 && s.peer[destination] == dg)
}

func (m *Model) bindInfiniBandSend(q *infiniBandQP, r *transport.SendRequest) error {
	s := &m.ib.sessions
	r.SourceGeneration = s.local[q.config.QPN]
	destination := q.config.DestinationQPN
	lid := q.config.DestinationLID
	if q.config.Type == transport.UD {
		if err := m.resolveInfiniBandGlobalRoute(&r.Route, r.SourceGIDIndex, &r.DestinationLID); err != nil {
			return err
		}
		destination = r.DestinationQPN
		lid = r.DestinationLID
	}
	localLID := m.ib.port.Snapshot().LID
	r.Local = localLID != 0 && localLID != 0xffff && lid == localLID
	route := q.config.Route
	if q.config.Type == transport.UD {
		route = r.Route
	}
	if route.Present {
		if !m.localInfiniBandGID(route.SourceGID) {
			return ibFailure("InfiniBand source GID is no longer assigned to the port", nil)
		}
		r.Local = r.Local && m.localInfiniBandGID(route.DestinationGID)
	}
	// The implicit SMA exists without a guest QP0. Classify only the four-byte
	// MAD prefix here; PostSend immediately copies/validates the entire payload.
	if q.config.Type == transport.UD && destination == 0 {
		var prefix [4]byte
		n, total := 0, uint64(len(r.Inline))
		if r.Inline != nil {
			n = copy(prefix[:], r.Inline)
		} else {
			for _, sge := range r.SGEs {
				total += uint64(sge.Length)
				count := min(int(sge.Length), len(prefix)-n)
				if count != 0 {
					if err := (infiniBandMemory{m}).Read(q.config.PD, sge.Key, sge.Address, prefix[n:n+count], false); err != nil {
						return ibFailure("InfiniBand management send DMA failed", errors.Join(transport.ErrLocalProtection, err))
					}
					n += count
				}
			}
		}
		if n == 4 && total == management.MADSize && prefix[3]&0x80 == 0 && (prefix[1] == management.ClassDirectedRoute || prefix[1] == management.ClassLIDRouted) {
			r.DestinationGeneration = 1
			return nil
		}
	}
	if r.Local {
		r.DestinationGeneration = s.local[destination]
		if q.config.Type != transport.UD {
			s.localBound[q.config.QPN] = r.DestinationGeneration
			delete(s.bound, q.config.QPN)
		}
		return nil
	}
	if s.peer[destination] == 0 {
		// Give a newly created peer QP time to announce itself. After this
		// bounded discovery interval, an absent peer has normal UD loss or
		// RC retry-exhaustion semantics; its token remains zero forever.
		deadline, waiting := s.waiting[q.config.QPN]
		if !waiting {
			deadline = time.Now().Add(time.Second)
			s.waiting[q.config.QPN] = deadline
		}
		if time.Now().Before(deadline) {
			return ibFailure("InfiniBand peer QP snapshot is pending", transport.ErrCapacity)
		}
	}
	delete(s.waiting, q.config.QPN)
	r.DestinationGeneration = s.peer[destination]
	if q.config.Type != transport.UD {
		s.bound[q.config.QPN] = r.DestinationGeneration
		delete(s.localBound, q.config.QPN)
	}
	return nil
}
