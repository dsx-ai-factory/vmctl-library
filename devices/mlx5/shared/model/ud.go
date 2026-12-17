// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"

	"github.com/NVIDIA/vmctl/devices/mlx5/shared/roce"
)

// udQP owns a private host receive ring. UD has no acknowledgements, retry
// window or connected peer; each send carries its own address vector.
type udQP struct {
	owner    uint16
	receive  dmaRing
	consumer uint32
}

func (m *Model) createUDQP(in, out []byte) error {
	fail := func(s byte) error { m.resourceFailure(out, s); return nil }
	uid := binary.BigEndian.Uint16(in[2:])
	c := in[24:256]
	if uid == 0 {
		return fail(3)
	}
	if !m.userContexts[uid] {
		return fail(5)
	}
	if qpGet(c, 0, 4) != 0 || qpGet(c, 0x50, 1) != 0 || qpGet(c, 0x565, 3) != 0 || qpGet(c, 0x683, 1) != 0 || qpGet(c, 0x49c, 4) != 0 {
		return fail(3)
	}
	for _, r := range []resourceKey{{0x800, uint32(qpGet(c, 0x28, 24))}, {0x802, uint32(qpGet(c, 0x68, 24))}} {
		if !m.resources[r] || m.resourceOwners[r] != uid {
			return fail(5)
		}
	}
	for _, off := range []int{0x3e8, 0x4e8} {
		cq := m.cqs[uint32(qpGet(c, off, 24))]
		if cq == nil || cq.owner != uid || cq.dumem != 0 {
			return fail(5)
		}
	}
	rqlog, stride, sqlog, page := uint(qpGet(c, 0x49, 4)), uint(qpGet(c, 0x4d, 3))+4, uint(qpGet(c, 0x51, 4)), uint(qpGet(c, 0xa3, 5))+12
	if rqlog > 11 || sqlog > 11 || stride > 8 || page > 30 || qpGet(c, 0x500, 64)&7 != 0 {
		return fail(3)
	}
	rqsize, sqsize := uint64(1)<<(rqlog+stride), uint64(1)<<(sqlog+6)
	offset := qpGet(c, 0x494, 6) * 64
	pages := (offset + rqsize + sqsize + (1 << page) - 1) >> page
	if uint64(len(in)-272) != pages*8 {
		return fail(3)
	}
	pas := make([]uint64, pages)
	for i := range pas {
		pas[i] = binary.BigEndian.Uint64(in[272+i*8:])
		if pas[i] == 0 || pas[i]&((1<<page)-1) != 0 || pas[i] > ^uint64(0)-(1<<page)+1 {
			return fail(3)
		}
	}
	if len(m.rdmaQPs) >= int(m.resourceLimit("max_qp", 64)) || m.nextRDMAQP >= 0xffffff {
		return fail(0xf)
	}
	q := &rdmaQP{ud: &udQP{owner: uid, receive: dmaRing{Pages: pas, BaseOffset: offset, PageShift: page, LogSize: rqlog, LogStride: stride}}, ring: dmaRing{Pages: pas, BaseOffset: offset + rqsize, PageShift: page, LogSize: sqlog, LogStride: 6}}
	copy(q.context[:], c)
	if m.nextRDMAQP < 0x400000 {
		m.nextRDMAQP = 0x400000
	}
	id := m.nextRDMAQP
	m.nextRDMAQP++
	m.rdmaQPs[id] = q
	binary.BigEndian.PutUint32(out[8:], id)
	return nil
}

func (m *Model) udQPCommand(q *rdmaQP, op uint16, in, out []byte) error {
	fail := func(s byte) error { m.resourceFailure(out, s); return nil }
	if binary.BigEndian.Uint16(in[2:]) != q.ud.owner || !m.userContexts[q.ud.owner] {
		return fail(5)
	}
	id := binary.BigEndian.Uint32(in[8:]) & 0xffffff
	switch op {
	case 0x501:
		delete(m.rdmaQPs, id)
	case 0x50a:
		// Never reuse a retired wire QPN for a different connection.
		q.retired = true
		q.state = 0
		q.send = nil
		q.issued = 0
		q.consumer = 0
		q.ud.consumer = 0
	case 0x50b:
		q.state = 6
	case 0x50d:
		if len(out) < 272 {
			return fail(0x51)
		}
		copy(out[16:], q.context[:])
		qpSet(out[16:], 0, 4, uint64(q.state))
	case 0x502, 0x503, 0x504:
		if len(in) < 256 || q.retired || q.state != byte(op-0x502) {
			return fail(4)
		}
		c := in[24:256]
		if op == 0x502 {
			// Initial port selection and QKey; allocation resources remain immutable.
			if pd := qpGet(c, 0x28, 24); pd != 0 && pd != qpGet(q.context[:], 0x28, 24) {
				return fail(3)
			}
			qpSet(q.context[:], 0x540, 32, qpGet(c, 0x540, 32))
			q.context[61] = c[61]
		}
		if binary.BigEndian.Uint32(in[16:])&(1<<5) != 0 {
			qpSet(q.context[:], 0x540, 32, qpGet(c, 0x540, 32))
		}
		if op == 0x504 {
			qpSet(q.context[:], 0x3c8, 24, qpGet(c, 0x3c8, 24))
		}
		q.state++
	default:
		return fail(2)
	}
	return nil
}

func (m *Model) udKey(q *rdmaQP, key uint32, address, length uint64, write bool) bool {
	pd := uint32(qpGet(q.context[:], 0x28, 24))
	return m.resourceOwners[resourceKey{0x800, pd}] == q.ud.owner && m.registeredKeys[key>>8] == nil && m.keyRange(key, pd, address, length, write)
}

func (m *Model) prepareUD(id uint32, q *rdmaQP) (*rdmaSend, error) {
	var db [4]byte
	if err := m.memory.Read(qpGet(q.context[:], 0x500, 64)+4, db[:]); err != nil {
		return nil, dmaFailure("read UD send producer", err)
	}
	pending := (binary.BigEndian.Uint32(db[:]) - q.issued) & 65535
	if pending == 0 {
		return nil, nil
	}
	s := &rdmaSend{counter: q.issued, blocks: 1}
	if pending > uint32(1)<<q.ring.LogSize {
		s.failure = 1
		return s, nil
	}
	if err := m.ringTransfer(q.ring, uint64(q.issued)*64, s.control[:], false); err != nil {
		return nil, err
	}
	ds := int(s.control[7] & 63)
	s.blocks = uint32((ds + 3) / 4)
	if ds < 4 || s.blocks > pending || binary.BigEndian.Uint32(s.control[4:])>>8 != id || binary.BigEndian.Uint16(s.control[1:]) != uint16(q.issued) || s.control[3] != 0xa {
		s.blocks = min(max(s.blocks, 1), pending)
		s.failure = 2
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
	av := w[16:64]
	dest := binary.BigEndian.Uint32(av[8:])
	sgid := int((binary.BigEndian.Uint32(av[28:]) >> 20) & 255)
	mapped := func(a []byte) bool { return allZero(a[:10]) && a[10] == 255 && a[11] == 255 }
	if dest&0xff000000 != 0x80000000 || dest&0xffffff == 0 || sgid >= len(m.roceAddresses) || allZero(av[32:48]) || allZero(m.roceAddresses[sgid][:16]) || av[20]&1 != 0 || allZero(av[20:26]) {
		s.failure = 2
		return s, nil
	}
	source := m.roceAddresses[sgid]
	version1 := roceAddressVersion1(source)
	if (source[27] != 0 && source[27] != 2) || !version1 && (!mapped(av[32:48]) || !mapped(source[:])) {
		s.failure = 2
		return s, nil
	}
	var data []byte
	pd := uint32(qpGet(q.context[:], 0x28, 24))
	for off := 64; off < len(w); off += 16 {
		n := binary.BigEndian.Uint32(w[off:])
		if n&0x80000000 != 0 {
			n &= 0x7fffffff
			if n > 4096-uint32(len(data)) || int(n) > len(w)-off-4 {
				s.failure = 1
				return s, nil
			}
			data = append(data, w[off+4:off+4+int(n)]...)
			break
		}
		if n > 4096-uint32(len(data)) {
			s.failure = 1
			return s, nil
		}
		key, addr := binary.BigEndian.Uint32(w[off+4:]), binary.BigEndian.Uint64(w[off+8:])
		if !m.udKey(q, key, addr, uint64(n), false) {
			s.failure = 4
			return s, nil
		}
		start := len(data)
		data = append(data, make([]byte, n)...)
		if _, err := m.keyTransfer(key, pd, addr, data[start:], false); err != nil {
			return nil, err
		}
	}
	// UD messages are a single datagram and cannot be segmented like RC writes.
	overhead := 52
	if version1 {
		overhead = 64
	}
	if len(data)+overhead+((-len(data))&3) > int(m.port.mtu) {
		s.failure = 1
		return s, nil
	}
	qkey := binary.BigEndian.Uint32(av)
	if qkey&0x80000000 != 0 {
		qkey = uint32(qpGet(q.context[:], 0x540, 32))
	}
	p := roce.Packet{Version1: version1, FlowLabel: binary.BigEndian.Uint32(av[28:]) & 0xfffff, HopLimit: av[27], Opcode: roce.UDSendOnly, QPN: dest & 0xffffff, SourceQPN: id, QKey: qkey, PSN: uint32(qpGet(q.context[:], 0x3c8, 24)), SourcePort: binary.BigEndian.Uint16(av[14:]), DSCP: av[26] >> 2, ECN: av[26] & 3, Payload: data}
	copy(p.SourceMAC[:], m.port.mac[:])
	copy(p.DestinationMAC[:], av[20:26])
	copy(p.SourceIP[:], source[12:16])
	copy(p.SourceGID[:], source[:16])
	copy(p.DestinationGID[:], av[32:48])
	copy(p.DestinationIP[:], av[44:48])
	frame, err := roce.Encode(p)
	if err != nil {
		return nil, err
	}
	s.frames = [][]byte{frame}
	qpSet(q.context[:], 0x3c8, 24, uint64((p.PSN+1)&0xffffff))
	return s, nil
}

func (m *Model) pumpUD(id uint32, q *rdmaQP) (bool, error) {
	if q.retired || (q.state != 3 && q.state != 6) || !m.userContexts[q.ud.owner] {
		return false, nil
	}
	// Bound each dispatch so Ethernet/RC queues keep making progress.
	for n := 0; n < 8; n++ {
		if q.send == nil {
			s, err := m.prepareUD(id, q)
			if err != nil {
				return false, err
			}
			if s == nil {
				return false, nil
			}
			q.issued += s.blocks
			q.send = s
		}
		s := q.send
		if s.failure == 0 && !s.acknowledged {
			if m.link == nil || !m.link.TryTransmit(s.frames[0]) {
				return true, nil
			}
			s.acknowledged = true
		}
		// Completion pressure must not retransmit an already accepted datagram.
		cq := m.cqs[uint32(qpGet(q.context[:], 0x3e8, 24))]
		before := cq.producer
		if err := m.rdmaCompletion(id, q, s, s.failure); err != nil {
			if cq.producer == before {
				return false, err
			}
			// The CQE is visible even if its EQ notification is backpressured.
			q.consumer += s.blocks
			q.send = s.next
			cq.pendingNotification = true
			m.tracePacketDrop(err)
		}
		if q.send == s {
			return true, nil
		}
	}
	return true, nil
}

func (m *Model) receiveUD(q *rdmaQP, p roce.Packet, frame []byte) error {
	if q.retired || (q.state != 2 && q.state != 3) || !m.userContexts[q.ud.owner] || p.QKey != uint32(qpGet(q.context[:], 0x540, 32)) || p.AckRequest {
		return nil
	}
	local := false
	for _, gid := range m.roceAddresses {
		matches := p.Version1 && roceAddressVersion1(gid) && p.DestinationGID == [16]byte(gid[:16]) && !allZero(gid[:16])
		if !p.Version1 && !roceAddressVersion1(gid) && allZero(gid[:10]) && gid[10] == 255 && gid[11] == 255 && p.DestinationIP == [4]byte(gid[12:16]) && p.DestinationIP != ([4]byte{}) {
			matches = true
		}
		if matches {
			local = true
			break
		}
	}
	if !local {
		return nil
	}
	var db [4]byte
	if err := m.memory.Read(qpGet(q.context[:], 0x500, 64), db[:]); err != nil {
		return dmaFailure("read UD receive producer", err)
	}
	pending := (binary.BigEndian.Uint32(db[:]) - q.ud.consumer) & 65535
	if pending == 0 || pending > uint32(1)<<q.ud.receive.LogSize {
		return nil
	}
	cqid := uint32(qpGet(q.context[:], 0x4e8, 24))
	available, err := m.cqAvailable(cqid)
	if err != nil || !available {
		return err
	}
	w := make([]byte, 1<<q.ud.receive.LogStride)
	if err = m.ringTransfer(q.ud.receive, uint64(q.ud.consumer)<<q.ud.receive.LogStride, w, false); err != nil {
		return err
	}
	// UD reserves a 40-byte network header area: the full GRH for v1,
	// or the IPv4 header in the last 20 bytes for IPv4/UDP v2.
	data := make([]byte, 40+len(p.Payload))
	if p.Version1 {
		copy(data[:40], frame[14:54])
	} else {
		copy(data[20:40], frame[14:34])
	}
	copy(data[40:], p.Payload)
	type segment struct {
		key     uint32
		address uint64
		length  int
	}
	var segments []segment
	left := len(data)
	syndrome := byte(0)
	for off := 0; off < len(w) && left > 0; off += 16 {
		n := int(binary.BigEndian.Uint32(w[off:]))
		key := binary.BigEndian.Uint32(w[off+4:])
		addr := binary.BigEndian.Uint64(w[off+8:])
		if n == 0 {
			continue
		}
		n = min(n, left)
		if !m.udKey(q, key, addr, uint64(n), true) {
			syndrome = 4
			break
		}
		segments = append(segments, segment{key, addr, n})
		left -= n
	}
	if syndrome == 0 && left != 0 {
		syndrome = 1
	}
	if syndrome == 0 {
		off := 0
		for _, s := range segments {
			if _, err = m.keyTransfer(s.key, uint32(qpGet(q.context[:], 0x28, 24)), s.address, data[off:off+s.length], true); err != nil {
				return err
			}
			off += s.length
		}
	}
	var event [64]byte
	binary.BigEndian.PutUint32(event[24:], 1<<28|p.SourceQPN)
	binary.BigEndian.PutUint32(event[44:], uint32(len(data)))
	binary.BigEndian.PutUint32(event[56:], p.QPN)
	binary.BigEndian.PutUint16(event[60:], uint16(q.ud.consumer))
	event[63] = 0x20 // response SEND
	if syndrome != 0 {
		event[63] = 0xe0
		event[55] = syndrome
		q.state = 6
	}
	cq := m.cqs[cqid]
	before := cq.producer
	err = m.completePacket(cqid, event)
	if cq.producer != before {
		q.ud.consumer++
		if err != nil {
			cq.pendingNotification = true
			m.tracePacketDrop(err)
			return nil
		}
	}
	return err
}

// An all-zero address is unconfigured. Nonzero programmed addresses use the
// hardware version encoding: 0 is Ethernet/GRH v1; 2 is UDP-encapsulated v2.
func roceAddressVersion1(address [32]byte) bool {
	return address[27] == 0 && !allZero(address[:16])
}
