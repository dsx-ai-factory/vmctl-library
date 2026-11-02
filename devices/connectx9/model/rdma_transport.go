// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: Apache-2.0
package model

import (
	"encoding/binary"
	"fmt"
	"github.com/nvidia-dev/vmctl/shared/mlx5/roce"
	"time"
)

const maxRDMAWrite = 1 << 20

type rdmaSend struct {
	frames       [][]byte
	index        int
	psn          uint32
	blocks       uint32
	control      [16]byte
	last         time.Time
	retries      int
	acknowledged bool
	failure      byte
}
type rdmaReceive struct {
	address   uint64
	key       uint32
	remaining uint32
	active    bool
}

func (m *Model) rdmaCompletion(id uint32, q *rdmaQP, s *rdmaSend, syndrome byte) error {
	cq := uint32(qpGet(q.context[:], 0x3e8, 24))
	ok, err := m.cqAvailable(cq)
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}
	if s.control[11]&8 != 0 || syndrome != 0 {
		var event [64]byte
		binary.BigEndian.PutUint32(event[56:], uint32(s.control[3])<<24|id)
		binary.BigEndian.PutUint16(event[60:], uint16(q.consumer))
		if syndrome != 0 {
			event[63] = 0xd0
			event[55] = syndrome
			q.state = 6
		}
		if err := m.completePacket(cq, event); err != nil {
			return err
		}
	}
	q.consumer += s.blocks
	q.send = nil
	return nil
}
func (m *Model) prepareRDMA(id uint32, q *rdmaQP) (*rdmaSend, error) {
	var producer [4]byte
	if err := m.memory.Read(qpGet(q.context[:], 0x500, 64)+4, producer[:]); err != nil {
		return nil, dmaFailure("read RDMA send producer", err)
	}
	pending := (binary.BigEndian.Uint32(producer[:]) - q.consumer) & 65535
	if pending == 0 {
		return nil, nil
	}
	s := &rdmaSend{blocks: 1}
	if pending > uint32(1)<<q.ring.logSize {
		s.failure = 1
		return s, nil
	}
	control := new([16]byte)
	if err := m.ringTransfer(q.ring, uint64(q.consumer)*64, control[:], false); err != nil {
		return nil, err
	}
	s.control = *control
	ds := int(s.control[7] & 63)
	s.blocks = uint32((ds + 3) / 4)
	if ds < 3 || s.blocks > pending || binary.BigEndian.Uint32(s.control[4:])>>8 != id || binary.BigEndian.Uint16(s.control[1:]) != uint16(q.consumer) || s.control[3] != 8 {
		s.failure = 2
		s.blocks = min(max(s.blocks, 1), pending)
		return s, nil
	}
	w := make([]byte, ds*16)
	if err := m.ringTransfer(q.ring, uint64(q.consumer)*64, w, false); err != nil {
		return nil, err
	}
	pd := uint32(qpGet(q.context[:], 0x28, 24))
	var data []byte
	for offset := 32; offset < len(w); offset += 16 {
		n := binary.BigEndian.Uint32(w[offset:])
		if n&0x80000000 != 0 {
			s.failure = 2
			return s, nil
		}
		if n > maxRDMAWrite-uint32(len(data)) {
			s.failure = 1
			return s, nil
		}
		start := len(data)
		data = append(data, make([]byte, n)...)
		ok, err := m.keyTransfer(binary.BigEndian.Uint32(w[offset+4:]), pd, binary.BigEndian.Uint64(w[offset+8:]), data[start:], false)
		if err != nil {
			return nil, err
		}
		if !ok {
			s.failure = 4
			return s, nil
		}
	}
	mtu := qpGet(q.context[:], 0x40, 3)
	if mtu < 1 || mtu > 5 {
		s.failure = 2
		return s, nil
	}
	chunk := 1 << (mtu + 7)
	address := binary.BigEndian.Uint64(w[16:])
	key := binary.BigEndian.Uint32(w[24:])
	psn := uint32(qpGet(q.context[:], 0x3c8, 24))
	sourceIndex := int(q.context[33])
	if sourceIndex >= len(m.roceAddresses) {
		s.failure = 2
		return s, nil
	}
	source := m.roceAddresses[sourceIndex]
	p := roce.Packet{QPN: uint32(qpGet(q.context[:], 0xa8, 24)), Address: address, Key: key, Length: uint32(len(data)), AckRequest: true}
	copy(p.SourceMAC[:], m.port.mac[:])
	copy(p.DestinationMAC[:], q.context[62:68])
	copy(p.SourceIP[:], source[12:16])
	copy(p.DestinationIP[:], q.context[52:56])
	for offset := 0; offset < len(data) || offset == 0; {
		n := min(int(chunk), len(data)-offset)
		p.PSN = psn
		p.Payload = data[offset : offset+n]
		switch {
		case len(data) <= int(chunk):
			p.Opcode = roce.WriteOnly
		case offset == 0:
			p.Opcode = roce.WriteFirst
		case offset+n == len(data):
			p.Opcode = roce.WriteLast
		default:
			p.Opcode = roce.WriteMiddle
		}
		frame, err := roce.Encode(p)
		if err != nil {
			return nil, err
		}
		s.frames = append(s.frames, frame)
		offset += n
		psn = (psn + 1) & 0xffffff
		if n == 0 {
			break
		}
	}
	s.psn = uint32(qpGet(q.context[:], 0x3c8, 24))
	qpSet(q.context[:], 0x3c8, 24, uint64(psn))
	return s, nil
}
func (m *Model) pumpRDMA() error {
	if m.rdmaRetry != nil {
		m.rdmaRetry.Stop()
		m.rdmaRetry = nil
	}
	waiting := false
	defer func() {
		if waiting && m.notifier != nil {
			m.rdmaRetry = time.AfterFunc(10*time.Millisecond, m.notifier.Notify)
		}
	}()
	for id, q := range m.rdmaQPs {
		if q.state != 3 || qpGet(q.context[:], 8, 8) != 0 {
			continue
		}
		for budget := 0; budget < 32; budget++ {
			if q.send == nil {
				var err error
				q.send, err = m.prepareRDMA(id, q)
				if err != nil {
					return err
				}
			}
			s := q.send
			if s == nil {
				break
			}
			waiting = true
			if s.failure != 0 || s.acknowledged {
				if err := m.rdmaCompletion(id, q, s, s.failure); err != nil {
					return err
				}
				if q.send != nil || q.state != 3 {
					break
				}
				continue
			}
			if !s.last.IsZero() && time.Since(s.last) < 100*time.Millisecond {
				break
			}
			if s.retries >= 7 {
				s.failure = 0x15
				continue
			}
			if m.link != nil && m.link.TryTransmit(s.frames[s.index]) {
				s.last = time.Now()
				s.retries++
			}
			break
		}
	}
	return nil
}
func (m *Model) receiveRDMA(frame []byte) error {
	p, err := roce.Decode(frame)
	if err != nil {
		return nil // Bad wire packets are dropped; the sender retries.
	}
	if p.DestinationMAC != m.port.mac {
		return nil
	}
	q := m.rdmaQPs[p.QPN]
	if q == nil || q.state < 2 || q.state > 3 || qpGet(q.context[:], 8, 8) != 0 {
		return nil
	}
	if p.Opcode == roce.Ack {
		s := q.send
		if s == nil || p.PSN != (s.psn+uint32(s.index))&0xffffff {
			return nil
		}
		if p.Syndrome&0xe0 == 0x60 {
			s.failure = 0x13
			return nil
		}
		if p.Syndrome&0xe0 != 0 {
			return nil
		}
		s.index++
		s.retries = 0
		s.last = time.Time{}
		if s.index == len(s.frames) {
			s.acknowledged = true
		}
		return nil
	}
	expected := uint32(qpGet(q.context[:], 0x4a8, 24))
	ack := roce.Packet{Opcode: roce.Ack, QPN: uint32(qpGet(q.context[:], 0xa8, 24)), PSN: p.PSN, SourceMAC: p.DestinationMAC, DestinationMAC: p.SourceMAC, SourceIP: p.DestinationIP, DestinationIP: p.SourceIP, Syndrome: 0x1f, MSN: q.msn}
	if p.PSN != expected {
		if ((expected - p.PSN) & 0xffffff) < 0x800000 { // Re-ACK duplicates, never replay writes.
			b, err := roce.Encode(ack)
			if err != nil {
				return err
			}
			if m.link != nil {
				m.link.TryTransmit(b)
			}
			return nil
		}
		return nil // Sender retries the missing PSN.
	}
	r := q.receive
	if p.Opcode == roce.WriteFirst || p.Opcode == roce.WriteOnly {
		r = rdmaReceive{address: p.Address, key: p.Key, remaining: p.Length, active: true}
		ctx := m.mkeys[p.Key>>8]
		if p.Length > maxRDMAWrite || qpGet(q.context[:], 0x491, 1) == 0 || ctx == nil || get(ctx, "mkc", "rw") == 0 || !m.keyRange(p.Key, uint32(qpGet(q.context[:], 0x28, 24)), p.Address, uint64(p.Length), true) {
			ack.Syndrome = 0x62
			r.active = false
		}
	}
	last := p.Opcode == roce.WriteLast || p.Opcode == roce.WriteOnly
	if ack.Syndrome == 0x1f && (!r.active || uint32(len(p.Payload)) > r.remaining || last && uint32(len(p.Payload)) != r.remaining) {
		ack.Syndrome = 0x61
	}
	if ack.Syndrome == 0x1f {
		ok, err := m.keyTransfer(r.key, uint32(qpGet(q.context[:], 0x28, 24)), r.address, p.Payload, true)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("RDMA key changed during receive")
		}
		r.address += uint64(len(p.Payload))
		r.remaining -= uint32(len(p.Payload))
		if last {
			r.active = false
			q.msn++
			ack.MSN = q.msn
		}
		q.receive = r
		qpSet(q.context[:], 0x4a8, 24, uint64((expected+1)&0xffffff))
	}
	b, err := roce.Encode(ack)
	if err != nil {
		return err
	}
	if m.link != nil {
		m.link.TryTransmit(b)
	}
	return nil
}
