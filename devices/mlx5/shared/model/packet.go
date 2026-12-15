// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package model

import (
	"encoding/binary"
	"errors"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"slices"

	"github.com/NVIDIA/vmctl/pkg/device"

	"github.com/NVIDIA/vmctl/devices/mlx5/shared/limits"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/statistics"
)

type PacketLink interface {
	TryTransmit([]byte) bool
	TryReceive() ([]byte, bool)
}

func transmitResult(link PacketLink, frame []byte) device.SendResult {
	if detailed, ok := link.(interface {
		TransmitResult([]byte) device.SendResult
	}); ok {
		return detailed.TransmitResult(frame)
	}
	if link.TryTransmit(frame) {
		return device.SendQueued
	}
	return device.SendFull
}

var (
	wqDbrAddr = field("wq", "dbr_addr")
	wqPd      = field("wq", "pd")
	sqcState  = field("sqc", "state")
	sqcCqn    = field32("sqc", "cqn")
	rqcCqn    = field32("rqc", "cqn")
	rqcVsd    = field("rqc", "vsd")
)

type sendDMAScratch struct {
	producer [4]byte
	control  [16]byte
	wqe      [63 * 16]byte
}

func (m *Model) SetPacketLink(link PacketLink) {
	if link != nil && m.managedHost {
		link = &functionLink{m: m, link: link}
	}
	m.link = link
	if gated, ok := link.(interface{ SetReceiveReady(func() bool) }); ok {
		// Preboot owns its own receive rings before the normal HCA is ready.
		gated.SetReceiveReady(func() bool { return m.preboot.Active || m.linkUp() })
	}
}

func (m *Model) discardLinkPackets() {
	if link, ok := m.link.(interface{ Discard() }); ok {
		link.Discard()
	}
}

func (sq *nicObject) sendRunnable() bool {
	state := getField(sq.context, sqcState)
	return !sq.hairpin && (state == 1 || sq.registrationOnly && state == 3)
}

func (m *Model) transmit(id uint32, sq *nicObject) (bool, error) {
	if sq.hairpin {
		return false, nil
	}
	sq.wait = waitNone
	wq := sq.context[48:]
	if sq.txDMA == nil {
		sq.txDMA = new(sendDMAScratch)
	}
	producer := sq.txDMA.producer[:]
	doorbell := getField(wq, wqDbrAddr)
	if sq.nonWire || sq.registrationOnly || sq.umem != 0 {
		doorbell = sq.doorbell
	}
	if err := m.memory.Read(doorbell+4, producer[:]); err != nil {
		return false, dmaFailure("read send producer", err)
	}
	pc := binary.BigEndian.Uint32(producer[:]) & 0xffff
	pending := (pc - (sq.consumer & 0xffff)) & 0xffff
	if pending == 0 {
		return false, nil
	}
	if pending > uint32(1)<<sq.ring.LogSize {
		setField(sq.context, sqcState, 3)
		return false, nil
	}
	cqn := get32Field(sq.context, sqcCqn)
	available, err := m.cqAvailable(cqn)
	if err != nil || !available {
		if err == nil {
			sq.wait = waitCompletion
			m.stats.Add(statistics.TXCompletionWaits, 1)
		}
		return false, err
	}
	ctrl := sq.txDMA.control[:]
	if err := m.ringTransfer(sq.ring, uint64(sq.consumer)*64, ctrl[:], false); err != nil {
		return false, err
	}
	opcode := ctrl[3]

	if !sq.nonWire && !sq.registrationOnly && opcode != 0 && opcode != 0x2d && m.txRoot == 0 && !m.linkUp() {
		sq.wait = waitLink
		m.stats.Add(statistics.TXLinkWaits, 1)
		return false, nil
	}
	ds := int(ctrl[7] & 63)
	blocks := uint32((ds + 3) / 4)
	if sq.registrationOnly && getField(sq.context, sqcState) == 3 {
		return m.failSend(id, sq, ctrl[:], min(max(blocks, 1), pending), 5)
	}
	valid := (!sq.registrationOnly || opcode == 0x25) && ds > 0 && blocks <= pending && binary.BigEndian.Uint32(ctrl[4:8])>>8 == id && uint32(binary.BigEndian.Uint16(ctrl[1:3])) == sq.consumer&0xffff

	var commit func()
	var gtaStatus uint32
	if sq.nonWire {
		allowedFlags := byte(0x0c)
		if opcode == 0x2c && ctrl[0] == 0 {
			// OFED hws/send.c uses INITIATOR_SMALL (0x20) after dependent
			// ARG writes. This SQ commits each WQE before advancing its
			// consumer, so the next GTA entry already observes those writes.
			allowedFlags |= 0x20
		}
		valid = valid && (opcode == 0 && ds == 1 && allZero(ctrl[12:]) || (opcode == 0x2c || opcode == 0x2d) && ds == 8) && ctrl[7]&0xc0 == 0 && (ctrl[0] == 0 || opcode == 0x2c && ctrl[0] == 1 || opcode == 0x2d && (ctrl[0] == flowCounterASOOpmod || ctrl[0] == 2)) && allZero(ctrl[8:11]) && ctrl[11]&^allowedFlags == 0
	}

	if sq.pending == nil && valid && opcode != 0 {
		wqe := sq.txDMA.wqe[:ds*16]
		if err := m.ringTransfer(sq.ring, uint64(sq.consumer)*64, wqe, false); err != nil {
			return false, err
		}
		var frames [][]byte

		// The error CQE below is the terminal protocol response.

		if sq.nonWire && opcode == 0x2c {
			if ctrl[0] == 1 {
				commit, valid = m.prepareARG(sq, wqe)
			} else {
				var validationErr error
				commit, validationErr = m.prepareGTA(sq, wqe)
				valid = validationErr == nil
				if status, ok := validationErr.(gtaOperationError); ok {
					// Report a table-operation failure in the normal request CQE.
					// A malformed or unauthorized WQE still takes the fatal path.
					gtaStatus, valid = uint32(status), true
				} else if validationErr != nil {
					// The error CQE below is the terminal protocol response.
					m.traceValidationError(validationErr)
				}
			}
		} else if opcode == 0x25 {
			valid, err = m.applyUMR(sq, wqe)
		} else if sq.nonWire && opcode == 0x2d {
			if ctrl[0] == 2 {
				commit, valid = m.prepareMeterASO(sq, wqe)
			} else {
				commit, valid, err = m.prepareCounterASO(sq, wqe)
			}
		} else {
			if opcode == 0x2d {
				valid = m.writeMeterASO(sq, wqe)
			} else {
				frames, valid, err = m.sendFrames(sq, wqe)
			}
		}
		if err != nil {
			if sq.registrationOnly && errors.Is(err, dpa.ErrPermission) {
				m.traceValidationError(err)
				valid = false
			} else {
				return false, err
			}
		}
		if valid {
			if opcode == 0x0a || opcode == 0x0e {
				// qp.h mlx5_wqe_eth_seg.flow_table_metadata is BE32
				// at WQE24:28; all TSO segments inherit the same REG_A.
				frames, sq.pendingTX = m.steerTransmitWithRegisterA(frames, binary.BigEndian.Uint32(wqe[24:28]))
			}
			sq.pending = frames
			sq.sent = 0
		}
	}
	if !valid || opcode != 0 && opcode != 0x0a && opcode != 0x0e && opcode != 0x2d && opcode != 0x25 && !(sq.nonWire && opcode == 0x2c) {
		if sq.registrationOnly {
			return m.failSend(id, sq, ctrl[:], min(max(blocks, 1), pending), 2)
		}
		var event [64]byte
		event[63] = 0xd0
		event[55] = 2
		binary.BigEndian.PutUint32(event[56:60], uint32(opcode)<<24|id)
		binary.BigEndian.PutUint16(event[60:62], uint16(sq.consumer&0xffff))

		if sq.nonWire {
			before := m.cqs[cqn].producer
			err := m.completePacket(cqn, event)
			if m.cqs[cqn].producer != before {
				setField(sq.context, sqcState, 3)
			}
			return false, err
		}
		setField(sq.context, sqcState, 3)
		return false, m.completePacket(cqn, event)
	}
	for sq.sent < len(sq.pending) {
		// TX steering may retire DROP without carrier. Only surviving frames
		// wait here, retaining their evaluated bytes and counter transaction.
		if !m.linkUp() {
			sq.wait = waitLink
			m.stats.Add(statistics.TXLinkWaits, 1)
			return false, nil
		}
		queued := false

		if m.sf != nil {
			if sq.sent < len(sq.pendingTX) {
				eval := sq.pendingTX[sq.sent]
				m.parent.forwardManagedMetadata(m.function, id, sq.pending[sq.sent], &eval.metadata, eval.registerB, eval.flowTag)
			} else {
				m.parent.forwardManaged(m.function, id, sq.pending[sq.sent])
			}
			queued = true
		} else if m.embedded && m.managedUplink != nil {
			if sq.sent < len(sq.pendingTX) {
				eval := sq.pendingTX[sq.sent]
				m.forwardManagedMetadata(managerVport, id, sq.pending[sq.sent], &eval.metadata, eval.registerB, eval.flowTag)
			} else {
				m.forwardManaged(managerVport, id, sq.pending[sq.sent])
			}
			queued = true // Firmware drops complete the SQ; they are not transport stalls.
		} else {
			result := transmitResult(m.link, sq.pending[sq.sent])
			queued = result == device.SendQueued
			if result == device.SendDisconnected {
				m.stats.Add(statistics.TXDisconnectedWaits, 1)
			}
			if result == device.SendInvalid {
				m.stats.Add(statistics.TXInvalidRejections, 1)
			}
		}
		if !queued {
			sq.wait = waitTransport
			m.stats.Add(statistics.TXTransportWaits, 1)
			return false, nil
		}
		if sq.sent < len(sq.pendingTX) {
			sq.pendingTX[sq.sent].commit()
		}
		m.counters.tx.record(sq.pending[sq.sent])
		m.stats.Add(statistics.TXPackets, 1)
		m.stats.Add(statistics.TXBytes, uint64(len(sq.pending[sq.sent])))
		sq.sent++
	}
	sq.pending = nil
	sq.pendingTX = nil
	sq.sent = 0
	counter := sq.consumer
	if !sq.nonWire {
		sq.consumer += blocks
	}
	if ctrl[11]&0x8 != 0 || gtaStatus != 0 {
		var event [64]byte
		binary.BigEndian.PutUint32(event[44:48], gtaStatus)
		binary.BigEndian.PutUint32(event[56:60], uint32(opcode)<<24|id)
		binary.BigEndian.PutUint16(event[60:62], uint16(counter&0xffff))
		before := m.cqs[cqn].producer
		err := m.completePacket(cqn, event)
		// CQ ownership publication commits a non-wire WQE. Notification failure
		// after publication must not replay it; earlier DMA failure remains retryable.
		if sq.nonWire && m.cqs[cqn].producer != before {
			if commit != nil {
				commit()
			}
			sq.consumer += blocks
		}
		if err != nil {
			return false, err
		}
	} else if sq.nonWire {
		if commit != nil {
			commit()
		}
		sq.consumer += blocks
	}
	return true, nil
}

func (m *Model) failSend(id uint32, sq *nicObject, ctrl []byte, blocks uint32, syndrome byte) (bool, error) {
	if m.ResourceTrace != nil {
		m.ResourceTrace("mlx5 send-reject sq=%d consumer=%d opcode=%#x syndrome=%#x", id, sq.consumer, ctrl[3], syndrome)
	}
	var event [64]byte
	event[63] = 0xd0
	event[55] = syndrome
	binary.BigEndian.PutUint32(event[56:60], uint32(ctrl[3])<<24|id)
	binary.BigEndian.PutUint16(event[60:62], uint16(sq.consumer&0xffff))
	if err := m.completePacket(get32Field(sq.context, sqcCqn), event); err != nil {
		return false, err
	}
	sq.consumer += blocks
	sq.pending = nil
	sq.pendingTX = nil
	sq.sent = 0
	setField(sq.context, sqcState, 3)
	return true, nil
}

func (m *Model) sendFrames(sq *nicObject, wqe []byte) ([][]byte, bool, error) {
	if len(wqe) < 32 {
		return nil, false, nil
	}
	opcode := wqe[3]
	if opcode != 0x0a && opcode != 0x0e {
		return nil, false, nil
	}
	inline := int(binary.BigEndian.Uint16(wqe[28:30]))
	if inline > len(wqe)-30 {
		return nil, false, nil
	}
	dataOffset := 32
	if inline > 2 {
		dataOffset += ((inline - 2 + 15) / 16) * 16
	}

	pd := get32Field(sq.context[48:], wqPd)
	total := inline
	for offset := dataOffset; offset+16 <= len(wqe); offset += 16 {
		ds := wqe[offset : offset+16]
		length := int(binary.BigEndian.Uint32(ds[:4]))
		if length == 0 {
			continue
		}
		if length > 65536-total || !m.keyRange(binary.BigEndian.Uint32(ds[4:8]), pd, binary.BigEndian.Uint64(ds[8:]), uint64(binary.BigEndian.Uint32(ds[:4])), false) {
			return nil, false, nil
		}
		total += length
	}
	sq.txFrame = slices.Grow(sq.txFrame[:0], total)[:total]
	frame := sq.txFrame
	copy(frame, wqe[30:30+inline])
	start := inline
	for offset := dataOffset; offset+16 <= len(wqe); offset += 16 {
		ds := wqe[offset : offset+16]
		length := int(binary.BigEndian.Uint32(ds[:4]))
		if length == 0 {
			continue
		}
		address := binary.BigEndian.Uint64(ds[8:])
		if ok, err := m.keyTransfer(binary.BigEndian.Uint32(ds[4:8]), pd, address, frame[start:start+length], false); err != nil || !ok {
			return nil, false, err
		}
		start += length
	}
	if len(frame) < 14 {
		return nil, false, nil
	}
	if opcode == 0x0e {
		frames, ok := sq.segmentTCP(frame, int(binary.BigEndian.Uint16(wqe[22:24])))
		return frames, ok, nil
	}
	if len(frame) > limits.MaxFrame || !checksumPacket(frame, wqe[20]) {
		if m.ResourceTrace != nil {
			m.ResourceTrace("mlx5 send-frame-reject bytes=%d checksum_flags=%#x ethertype=%#x", len(frame), wqe[20], binary.BigEndian.Uint16(frame[12:14]))
		}
		return nil, false, nil
	}
	clear(sq.txFrames)
	sq.txFrames = append(sq.txFrames[:0], frame)
	return sq.txFrames, true, nil
}

func (m *Model) receive(rq *nicObject, frame []byte, flowTag uint32) (bool, error) {
	return m.receiveMetadata(rq, frame, flowTag, 0)
}

func (m *Model) receiveMetadata(rq *nicObject, frame []byte, flowTag, registerB uint32) (bool, error) {
	if rq.hairpin {
		return false, nil
	}
	wireFrame := frame
	wq := rq.context[48:]
	producer := m.packetDMA.receiveProducer[:]
	if err := m.memory.Read(rq.doorbell, producer); err != nil {
		return true, dmaFailure("read receive producer", err)
	}
	pending := (binary.BigEndian.Uint32(producer[:]) - (rq.consumer & 0xffff)) & 0xffff
	if pending == 0 {
		m.stats.Add(statistics.RXNoBuffer, 1)
		m.countOutOfBuffer(rq)
		return false, nil
	}
	if pending > uint32(1)<<rq.ring.LogSize {
		m.stats.Add(statistics.RXInvalidProducer, 1)
		return true, nil
	}
	cqn := get32Field(rq.context, rqcCqn)
	available, err := m.cqAvailable(cqn)
	if err != nil {
		return true, err
	}
	if !available {
		m.stats.Add(statistics.RXCompletionFull, 1)
		m.countOutOfBuffer(rq)
		return false, nil
	}
	wqe := m.packetDMA.receiveWQE[:1<<rq.ring.LogStride]
	if err := m.ringTransfer(rq.ring, uint64(rq.consumer)<<rq.ring.LogStride, wqe, false); err != nil {
		return true, err
	}
	pd := get32Field(wq, wqPd)
	remaining := frame
	var event [64]byte
	event[63] = 0x20
	if getField(rq.context, rqcVsd) == 0 && binary.BigEndian.Uint16(frame[12:14]) == 0x8100 && len(frame) >= 18 {
		event[29] |= 1
		copy(event[30:32], frame[14:16])
		m.receiveVLAN = slices.Grow(m.receiveVLAN[:0], len(frame)-4)[:len(frame)-4]
		copy(m.receiveVLAN, frame[:12])
		copy(m.receiveVLAN[12:], frame[16:])
		frame = m.receiveVLAN
		remaining = frame
	}

	left := len(remaining)
	for offset := 0; offset+16 <= len(wqe) && left > 0; offset += 16 {
		ds := wqe[offset : offset+16]
		n := min(int(binary.BigEndian.Uint32(ds[:4])&0x7fffffff), left)
		if n == 0 {
			continue
		}
		if !m.receiveKeyRange(rq.owner, binary.BigEndian.Uint32(ds[4:8]), pd, binary.BigEndian.Uint64(ds[8:]), uint64(n)) {
			m.stats.Add(statistics.RXProtectionError, 1)
			event[63], event[55] = 0xe0, 4
			break
		}
		left -= n
	}
	// The preflight walked every fragment this frame would use, so bytes left
	// over mean the posted buffers are too small. Decide that here, before any
	// DMA, and drop the whole frame: a poll-mode driver that takes the byte
	// count without checking the opcode must not see a prefix of the frame
	// followed by stale buffer contents.
	faulted := event[55] == 4
	oversized := !faulted && left > 0
	for offset := 0; event[55] != 4 && !oversized && offset+16 <= len(wqe) && len(remaining) > 0; offset += 16 {
		ds := wqe[offset : offset+16]
		// Bit 31 is MLX5_HW_START_PADDING, not part of the posted capacity.
		length := int(binary.BigEndian.Uint32(ds[:4]) & 0x7fffffff)
		key := binary.BigEndian.Uint32(ds[4:8])
		address := binary.BigEndian.Uint64(ds[8:])
		n := min(length, len(remaining))
		if n == 0 {
			continue
		}
		ok, err := m.receiveKeyWrite(rq.owner, key, pd, address, remaining[:n])
		if err != nil {
			return true, err
		}
		if !ok {
			event[63], event[55] = 0xe0, 4
			break
		}

		remaining = remaining[n:]
	}
	if oversized {
		m.stats.Add(statistics.RXBufferTooSmall, 1)
		event[63], event[55] = 0xe0, 1
	}
	// An error completion reports the bytes written. A frame rejected before
	// any DMA, as oversized or by the key preflight, wrote none, so its byte
	// count stays zero. A key that fails only at write time may follow
	// fragments already written; that completion keeps the frame length.
	if !oversized && !faulted {
		binary.BigEndian.PutUint32(event[44:48], uint32(len(frame)&0xffff))
	}
	if event[63] == 0x20 {
		binary.BigEndian.PutUint16(event[20:22], receiveChecksum(frame))
	}
	binary.BigEndian.PutUint32(event[36:40], registerB)
	binary.BigEndian.PutUint32(event[56:60], flowTag)
	binary.BigEndian.PutUint16(event[60:62], uint16(rq.consumer&0xffff))
	rq.consumer++
	if err := m.completePacket(cqn, event); err != nil {
		return true, err
	}
	if event[63] == 0x20 {
		m.counters.rx.record(wireFrame)
		m.stats.Add(statistics.RXPackets, 1)
		m.stats.Add(statistics.RXBytes, uint64(len(frame)))
	}
	return true, nil
}
