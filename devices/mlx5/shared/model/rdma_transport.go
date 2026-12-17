// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"errors"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"log"
	"time"

	"github.com/NVIDIA/vmctl/devices/mlx5/shared/queue"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/rc"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/roce"
)

const maxRDMAWrite = 1 << 20

type rdmaSend struct {
	retryNext, retryEnd int
	next                *rdmaSend
	sent                int
	counter             uint32
	frames              [][]byte
	index               int
	psn                 uint32
	blocks              uint32
	control             [16]byte
	acknowledged        bool
	failure             byte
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
	if q.dpaOwner != 0 {
		return nil, nil
	}
	var producer [4]byte
	if err := m.memory.Read(qpGet(q.context[:], 0x500, 64)+4, producer[:]); err != nil {
		return nil, dmaFailure("read RDMA send producer", err)
	}
	pending := (binary.BigEndian.Uint32(producer[:]) - q.issued) & 65535
	if pending == 0 {
		return nil, nil
	}
	s := &rdmaSend{blocks: 1, counter: q.issued}
	defer func() {
		if s.failure != 0 {
			log.Printf("RDMA send reject qpn=%#x issued=%d producer=%d pending=%d syndrome=%d control=%x mtu=%d source_index=%d source_count=%d", id, q.issued, binary.BigEndian.Uint32(producer[:]), pending, s.failure, s.control, qpGet(q.context[:], 0x40, 3), q.context[33], len(m.roceAddresses))
		}
	}()
	if pending > uint32(1)<<q.ring.LogSize {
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
	p := roce.Packet{Version1: roceAddressVersion1(source), QPN: uint32(qpGet(q.context[:], 0xa8, 24)), Address: address, Key: key, Length: uint32(len(data)), AckRequest: true}
	p.DSCP, p.ECN = rdmaTrafficClass(q)
	p.SourcePort = uint16(qpGet(q.context[:], 0x1d0, 16))
	copy(p.SourceMAC[:], m.port.mac[:])
	copy(p.DestinationMAC[:], q.context[62:68])
	copy(p.SourceIP[:], source[12:16])
	copy(p.SourceGID[:], source[:16])
	copy(p.DestinationGID[:], q.context[40:56])
	copy(p.DestinationIP[:], q.context[52:56])
	// A send owns its complete wire image until ACK/retry retirement. Allocate
	// one backing buffer for all segments rather than one buffer per packet;
	// never recycle it while another in-flight send may still reference it.
	frameCount := max(1, (len(data)+int(chunk)-1)/int(chunk))
	s.frames = make([][]byte, 0, frameCount)
	// Bound each frame by Ethernet, IPv4, UDP, BTH, RETH, padding and ICRC.
	const writeOverhead = 14 + 40 + 12 + 16 + 3 + 4
	wire := make([]byte, 0, len(data)+frameCount*writeOverhead)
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
		start := len(wire)
		var err error
		wire, err = roce.AppendEncode(wire, p)
		if err != nil {
			return nil, err
		}
		// An append to one frame must not overwrite a later segment.
		s.frames = append(s.frames, wire[start:len(wire):len(wire)])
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

func (m *Model) pumpRDMA() error { return m.pumpRDMAAt(time.Now()) }
func (m *Model) pumpRDMAAt(now time.Time) error {
	if m.rdmaRetry != nil {
		m.rdmaRetry.Stop()
		m.rdmaRetry = nil
	}
	waiting := false
	defer func() {
		if waiting && m.notifier != nil {
			delay := 10 * time.Millisecond
			// A configured flow may become eligible before the normal retry
			// poll. Do not turn nanosecond pacing into a fixed 100 Hz throttle.
			for _, q := range m.rdmaQPs {
				if q.state != 3 || q.send == nil || q.pacer == nil {
					continue
				}
				if next := q.pacer.Next(); next.After(now) && next.Sub(now) < delay {
					delay = next.Sub(now)
				}
			}
			m.rdmaRetry = time.AfterFunc(delay, m.notifier.Notify)
		}
	}()
	if m.pccResponder != nil {
		if _, err := m.pccResponder.Transmit(now, uint32(now.Sub(m.started).Nanoseconds()), func(frame []byte) bool {
			return m.link != nil && m.link.TryTransmit(frame)
		}); err != nil {
			return err
		}
		waiting = m.pccResponder.Pending() != 0
	}
	for _, outbox := range m.dpaOutboxes {
		binding := outbox.pcc
		if binding == nil || binding.closed {
			continue
		}
		binding.probeWire.Expire(now)
		if err := binding.transmitProbes(m, now); err != nil {
			return err
		}
		if err := binding.probeWire.Retry(func(result dpa.PCCProbeResult) error {
			return binding.publishProbe(m, result)
		}); err != nil {
			if !errors.Is(err, dpa.ErrBusy) && !errors.Is(err, dpa.ErrLimit) {
				return err
			}
		}
		// Includes unanswered requests so expiry still runs without more data.
		waiting = waiting || binding.probes.Pending() != 0
	}
	for _, id := range m.rdmaPumpOrder() {
		q := m.rdmaQPs[id]
		if q.ud != nil {
			busy, err := m.pumpUD(id, q)
			if err != nil {
				return err
			}
			waiting = waiting || busy
			continue
		}
		if q.dpaOwner != 0 && q.hostRingUMEM != 0 && q.localPeer == id && q.state == 3 {
			if err := m.pumpHostCopy(id, q); err != nil {
				if err == queue.ErrReceive {
					waiting = true
				} else {
					return err
				}
			}
			continue
		}
		if q.dpaOwner != 0 && q.hostRingUMEM != 0 && q.localRQ != nil && q.state == 3 && !q.retired {
			if err := m.pumpHostLocalSend(id, q); err != nil {
				if err == queue.ErrReceive {
					waiting = true
				} else {
					return err
				}
			}
			continue
		}
		if q.dpaOwner != 0 || (q.state != 3 && q.state != 6) || qpGet(q.context[:], 8, 8) != 0 {
			continue
		}
		if q.pccTX != nil && q.pccTX.pending != nil {
			if err := q.pccTX.flush(m); err != nil {
				if !errors.Is(err, dpa.ErrBusy) && !errors.Is(err, dpa.ErrLimit) {
					return err
				}
				waiting = true
				continue
			}
		}
		if !m.TxWindow() {
			q.txWindow = rc.TransmitWindow{}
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
			q.retryPending = false
			q.last = time.Time{}
			q.retries = 0
			q.adaptive = rc.AdaptiveRetry{}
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
		if outstanding > 0 && q.last.IsZero() {
			q.last = now
		}
		if !m.AdaptiveRetransmission() {
			q.adaptive = rc.AdaptiveRetry{}
		}
		retry, exhausted := false, false
		if outstanding > 0 && !q.retryPending {
			if m.AdaptiveRetransmission() {
				q.adaptive.Start(q.last)
				retry, exhausted = q.adaptive.Poll(now)
			} else {
				retry = now.Sub(q.last) >= 100*time.Millisecond
				exhausted = retry && q.retries >= 7
			}
		}
		if exhausted {
			active.failure = 0x15
			continue
		}
		if retry {
			if m.TxWindow() {
				q.txWindow.Loss()
			}
			q.retries++
			q.last = now
			q.retryPending = true
			for s := q.send; s != nil; s = s.next {
				s.retryNext, s.retryEnd = s.index, s.sent
			}
		}
		if q.retryPending {
			blocked := false
			for s := q.send; s != nil; s = s.next {
				if s.acknowledged || s.failure != 0 {
					continue
				}
				if s.retryNext < s.index {
					s.retryNext = s.index
				}
				for s.retryNext < s.retryEnd {
					if !m.transmitRDMAFrame(q, now, s.frames[s.retryNext]) {
						blocked = true
						break
					}
					s.retryNext++
				}
				if blocked {
					break
				}
			}
			if blocked {
				continue
			}
			q.retryPending = false
		}
		for s := q.send; s != nil && outstanding < q.txWindow.Limit(); s = s.next {
			if s.failure != 0 {
				break
			}
			for s.sent < len(s.frames) && outstanding < q.txWindow.Limit() {
				if !m.transmitRDMAFrame(q, now, s.frames[s.sent]) {
					break
				}
				if outstanding == 0 {
					q.last = now
					if m.AdaptiveRetransmission() {
						q.adaptive.NewFlight(now)
					}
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
func (m *Model) receiveRDMA(frame []byte) error { return m.receiveRDMAAt(frame, time.Now()) }
func (m *Model) receiveRDMAAt(frame []byte, now time.Time) error {
	p, err := roce.Decode(frame)
	if err != nil {
		return nil
	}
	// UD management traffic needs separate PCC dispatch and must never enter
	// an RC QP merely because its destination QPN matches.
	if p.Opcode == roce.UDSendOnly {
		if p.DestinationMAC == m.port.mac {
			if q := m.rdmaQPs[p.QPN]; q != nil && q.ud != nil {
				return m.receiveUD(q, p, frame)
			}
		}
		if p.Version1 {
			return nil
		} // Public PCC probe management is IPv4/UDP only.
		return m.receivePCCProbe(p, now)
	}
	if p.DestinationMAC != m.port.mac {
		return nil
	}
	q := m.rdmaQPs[p.QPN]
	if q == nil || q.dpaOwner != 0 || q.state < 2 || q.state > 3 || qpGet(q.context[:], 8, 8) != 0 {
		return nil
	}

	if !allZero(q.context[62:68]) && !bytes.Equal(p.SourceMAC[:], q.context[62:68]) {
		return nil
	}
	sourceIndex := int(q.context[33])
	if p.Version1 {
		if sourceIndex >= len(m.roceAddresses) || !roceAddressVersion1(m.roceAddresses[sourceIndex]) || p.DestinationGID != [16]byte(m.roceAddresses[sourceIndex][:16]) || !bytes.Equal(p.SourceGID[:], q.context[40:56]) {
			return nil
		}
	} else if sourceIndex < len(m.roceAddresses) && roceAddressVersion1(m.roceAddresses[sourceIndex]) {
		return nil
	}
	if !p.Version1 && !allZero(q.context[52:56]) && !bytes.Equal(p.SourceIP[:], q.context[52:56]) {
		return nil
	}
	if p.Opcode == roce.CNP {
		if q.pccTX != nil && q.state == 3 {
			return q.pccTX.congestion(m, now)
		}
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
		acknowledged := 0
		for s := q.send; s != nil; s = s.next {
			old := s.index
			if s == target {
				s.index = advance
			} else {
				s.index = s.sent
			}
			acknowledged += s.index - old
			s.acknowledged = s.index == len(s.frames)
			if s == target {
				break
			}
		}
		if m.TxWindow() {
			q.txWindow.Progress(acknowledged)
		} else {
			q.txWindow = rc.TransmitWindow{}
		}
		q.retries = 0
		q.last = now
		if m.AdaptiveRetransmission() {
			q.adaptive.Progress(now)
		} else {
			q.adaptive = rc.AdaptiveRetry{}
		}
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

	psn := (q.window.Next - 1) & rc.Mask
	if syndrome != 0x1f {
		psn = q.window.Next
	}
	ack := roce.Packet{Version1: p.Version1, SourceGID: p.DestinationGID, DestinationGID: p.SourceGID, Opcode: roce.Ack, QPN: uint32(qpGet(q.context[:], 0xa8, 24)), PSN: psn, SourceMAC: p.DestinationMAC, DestinationMAC: p.SourceMAC, SourceIP: p.DestinationIP, DestinationIP: p.SourceIP, Syndrome: syndrome, MSN: q.msn}
	b, err := roce.Encode(ack)
	if err != nil {
		return err
	}
	if m.link != nil {
		m.link.TryTransmit(b)
	}
	return nil
}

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

// The optional PCC pacer owns only flow timing; link backpressure never advances
// its deadline. Both original frames and resumed retries pass through this gate.
func (m *Model) transmitRDMAFrame(q *rdmaQP, now time.Time, frame []byte) bool {
	if m.link == nil {
		return false
	}
	if q.pccTX != nil && q.pccTX.pending != nil {
		if err := q.pccTX.flush(m); err != nil {
			return false
		}
	}
	accepted := false
	if q.pacer != nil {
		accepted = q.pacer.TryTransmit(now, frame, m.link.TryTransmit)
	} else {
		accepted = m.link.TryTransmit(frame)
	}
	if accepted && q.pccTX != nil {
		var flags byte
		if packet, err := roce.Decode(frame); err == nil && packet.AckRequest {
			switch packet.Opcode {
			case roce.WriteFirst, roce.WriteMiddle, roce.WriteLast, roce.WriteOnly:
				flags = 1 // Public DOCA_PCC_DEV_TX_FLAG_ACK_EXPECTED.
			}
		}
		q.pccTX.accepted(m, now, len(frame), flags)
	}
	return accepted
}
