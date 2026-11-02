// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: Apache-2.0
package model

import (
	"bytes"
	"encoding/binary"
	"github.com/nvidia-dev/vmctl/shared/mlx5/rc"
	"github.com/nvidia-dev/vmctl/shared/mlx5/roce"
	"time"
)

const maxRDMAWrite = 1 << 20

type rdmaSend struct {
	next         *rdmaSend
	sent         int
	counter      uint32
	frames       [][]byte
	index        int
	psn          uint32
	blocks       uint32
	control      [16]byte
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
	if s.control[11]&8 != 0 || syndrome != 0 {
		ok, err := m.cqAvailable(cq)
		if err != nil {
			return err
		}
		if !ok {
			return nil
		}
		var event [64]byte
		binary.BigEndian.PutUint32(event[56:], uint32(s.control[3])<<24|id)
		binary.BigEndian.PutUint16(event[60:], uint16(s.counter))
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
	q.send = s.next
	return nil
}
func (m *Model) prepareRDMA(id uint32, q *rdmaQP) (*rdmaSend, error) {
	var producer [4]byte
	if err := m.memory.Read(qpGet(q.context[:], 0x500, 64)+4, producer[:]); err != nil {
		return nil, dmaFailure("read RDMA send producer", err)
	}
	pending := (binary.BigEndian.Uint32(producer[:]) - q.issued) & 65535
	if pending == 0 {
		return nil, nil
	}
	s := &rdmaSend{blocks: 1, counter: q.issued}
	if pending > uint32(1)<<q.ring.logSize {
		s.failure = 1
		return s, nil
	}
	control := new([16]byte)
	if err := m.ringTransfer(q.ring, uint64(q.issued)*64, control[:], false); err != nil {
		return nil, err
	}
	s.control = *control
	ds := int(s.control[7] & 63)
	s.blocks = uint32((ds + 3) / 4)
	if ds < 3 || s.blocks > pending || binary.BigEndian.Uint32(s.control[4:])>>8 != id || binary.BigEndian.Uint16(s.control[1:]) != uint16(q.issued) || s.control[3] != 8 {
		s.failure = 2
		s.blocks = min(max(s.blocks, 1), pending)
		return s, nil
	}
	if q.state == 6 {
		s.failure = 5
		return s, nil
	}
	w := make([]byte, ds*16)
	if err := m.ringTransfer(q.ring, uint64(q.issued)*64, w, false); err != nil {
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

// pumpRDMA pipelines up to eight WQEs and sixteen packets per QP. Completion
// remains ordered, and retry retransmits only the unacknowledged prefix/window.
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
		if (q.state != 3 && q.state != 6) || qpGet(q.context[:], 8, 8) != 0 {
			continue
		}
		count := 0
		var tail *rdmaSend
		for s := q.send; s != nil; s = s.next {
			count++
			tail = s
		}
		for count < 8 {
			if tail != nil && tail.failure != 0 {
				break
			}
			s, err := m.prepareRDMA(id, q)
			if err != nil {
				return err
			}
			if s == nil {
				break
			}
			q.issued += s.blocks
			if tail == nil {
				q.send = s
			} else {
				tail.next = s
			}
			tail = s
			count++
		}
		for q.send != nil && (q.send.acknowledged || q.send.failure != 0 || q.state == 6) {
			s := q.send
			syndrome := s.failure
			if q.state == 6 {
				syndrome = 5
			}
			if err := m.rdmaCompletion(id, q, s, syndrome); err != nil {
				return err
			}
			if q.send == s {
				break
			}
		}
		if q.send == nil {
			if count > 0 {
				waiting = true
			} // Refill after retiring a complete software batch.
			q.last = time.Time{}
			q.retries = 0
			continue
		}
		waiting = true
		if q.state != 3 {
			continue
		}
		active := q.send
		for active != nil && active.acknowledged {
			active = active.next
		}
		if active == nil || active.failure != 0 {
			continue
		} // CQ pressure is not a network timeout.
		outstanding := 0
		for s := q.send; s != nil; s = s.next {
			outstanding += s.sent - s.index
		}
		now := time.Now()
		if q.last.IsZero() {
			q.last = now
		}
		if now.Sub(q.last) >= 100*time.Millisecond {
			if q.retries >= 7 {
				active.failure = 0x15
				continue
			}
			q.retries++
			q.last = now
			for s := q.send; s != nil; s = s.next {
				for i := s.index; i < s.sent; i++ {
					if m.link == nil || !m.link.TryTransmit(s.frames[i]) {
						break
					}
				}
			}
		}
		for s := q.send; s != nil && outstanding < rc.WindowSize; s = s.next {
			if s.failure != 0 {
				break
			}
			for s.sent < len(s.frames) && outstanding < rc.WindowSize {
				if m.link == nil || !m.link.TryTransmit(s.frames[s.sent]) {
					break
				}
				s.sent++
				outstanding++
			}
			if s.sent < len(s.frames) {
				break
			}
		}
	}
	return nil
}
func (m *Model) receiveRDMA(frame []byte) error {
	p, err := roce.Decode(frame)
	if err != nil {
		return nil
	}
	if p.DestinationMAC != m.port.mac {
		return nil
	}
	q := m.rdmaQPs[p.QPN]
	if q == nil || q.state < 2 || q.state > 3 || qpGet(q.context[:], 8, 8) != 0 {
		return nil
	}
	// A configured path binds replies/data to its peer. Zero is used only by
	// isolated model fixtures without a configured address path.
	if !allZero(q.context[62:68]) && !bytes.Equal(p.SourceMAC[:], q.context[62:68]) {
		return nil
	}
	if !allZero(q.context[52:56]) && !bytes.Equal(p.SourceIP[:], q.context[52:56]) {
		return nil
	}
	if p.Opcode == roce.Ack {
		var target *rdmaSend
		advance := 0
		for s := q.send; s != nil; s = s.next {
			n := rc.Advance(s.psn, s.index, s.sent, p.PSN)
			if n > s.index {
				target = s
				advance = n
				break
			}
		}
		if target == nil {
			return nil
		}
		if p.Syndrome&0xe0 == 0x60 {
			target.failure = 0x13
			return nil
		}
		if p.Syndrome&0xe0 != 0 {
			return nil
		}
		for s := q.send; s != nil; s = s.next {
			if s == target {
				s.index = advance
			} else {
				s.index = s.sent
			}
			s.acknowledged = s.index == len(s.frames)
			if s == target {
				break
			}
		}
		q.retries = 0
		q.last = time.Now()
		return nil
	}
	if q.window.Classify(p.PSN) == rc.Buffered {
		p.Payload = bytes.Clone(p.Payload)
		q.window.Offer(p.PSN, p)
	}
	syndrome := byte(0x1f)
	for {
		next, ok := q.window.Peek()
		if !ok {
			break
		}
		syndrome, err = m.applyRDMA(q, next)
		if err != nil {
			return err
		}
		if syndrome != 0x1f {
			// Failed authorization/sequence permanently stops this receive QP. No
			// buffered later write may escape past the failed operation.
			q.state = 6
			q.window.Reset(q.window.Next)
			q.receive = rdmaReceive{}
			break
		}
		q.window.Commit()
		qpSet(q.context[:], 0x4a8, 24, uint64(q.window.Next))
	}
	// ACK only the retired prefix, never an out-of-order buffered packet.
	psn := (q.window.Next - 1) & rc.Mask
	if syndrome != 0x1f {
		psn = q.window.Next
	}
	ack := roce.Packet{Opcode: roce.Ack, QPN: uint32(qpGet(q.context[:], 0xa8, 24)), PSN: psn, SourceMAC: p.DestinationMAC, DestinationMAC: p.SourceMAC, SourceIP: p.DestinationIP, DestinationIP: p.SourceIP, Syndrome: syndrome, MSN: q.msn}
	b, err := roce.Encode(ack)
	if err != nil {
		return err
	}
	if m.link != nil {
		m.link.TryTransmit(b)
	}
	return nil
}

// applyRDMA is called only at the receive frontier. Validate the complete
// registration at FIRST, and revalidate permissions at each DMA segment.
func (m *Model) applyRDMA(q *rdmaQP, p roce.Packet) (byte, error) {
	r := q.receive
	first := p.Opcode == roce.WriteFirst || p.Opcode == roce.WriteOnly
	last := p.Opcode == roce.WriteLast || p.Opcode == roce.WriteOnly
	if first {
		if r.active {
			return 0x61, nil
		}
		r = rdmaReceive{address: p.Address, key: p.Key, remaining: p.Length, active: true}
	}
	if !r.active || uint32(len(p.Payload)) > r.remaining || last && uint32(len(p.Payload)) != r.remaining || !last && uint32(len(p.Payload)) >= r.remaining {
		return 0x61, nil
	}
	ctx := m.mkeys[r.key>>8]
	pd := uint32(qpGet(q.context[:], 0x28, 24))
	if r.remaining > maxRDMAWrite || qpGet(q.context[:], 0x491, 1) == 0 || ctx == nil || get(ctx, "mkc", "rw") == 0 || !m.keyRange(r.key, pd, r.address, uint64(r.remaining), true) {
		return 0x62, nil
	}
	ok, err := m.keyTransfer(r.key, pd, r.address, p.Payload, true)
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0x62, nil
	}
	r.address += uint64(len(p.Payload))
	r.remaining -= uint32(len(p.Payload))
	if last {
		r.active = false
		q.msn++
	}
	q.receive = r
	return 0x1f, nil
}
