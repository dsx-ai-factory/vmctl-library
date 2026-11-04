// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package transport

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"time"
)

// Receive accepts an owned packet after the adapter has authenticated the peer
// and validated its connection generation. Rejected packets return a diagnostic;
// the adapter owns logging it once. Remote failures also produce a wire NAK.
func (e *Engine) Receive(p Packet) error {
	if e.fault != nil {
		return e.fault
	}
	q := e.qps[p.DestinationQPN]
	if q == nil {
		return failure(p.DestinationQPN, "InfiniBand destination queue pair does not exist", nil)
	}
	if q.config.State < RTR || q.config.State == Error {
		return failure(p.DestinationQPN, "InfiniBand destination queue pair is not ready", nil)
	}
	management := q.config.QPN == 0
	if err := p.Route.Validate(); err != nil {
		return failure(p.DestinationQPN, "invalid InfiniBand received route", err)
	}
	if p.Route.Present && !slices.Contains(e.config.GIDs, p.Route.DestinationGID) {
		return failure(p.DestinationQPN, "InfiniBand destination GID does not match the port", nil)
	}
	if !management && p.DestinationLID != e.config.LID && !(p.Route.Present && p.DestinationLID == 0) {
		return failure(p.DestinationQPN, "InfiniBand destination LID does not match", fmt.Errorf("expected LID %#04x; actual LID %#04x", e.config.LID, p.DestinationLID))
	}
	if management && p.DestinationLID != 0 && p.DestinationLID != 0xffff && p.DestinationLID != e.config.LID {
		return failure(p.DestinationQPN, "InfiniBand management destination LID does not match", fmt.Errorf("expected LID %#04x, 0x0000, or 0xffff; actual LID %#04x", e.config.LID, p.DestinationLID))
	}
	if !management && !partitionMatches(p.PKey, q.config.PKey) {
		return failure(p.DestinationQPN, "InfiniBand partition membership does not permit delivery", fmt.Errorf("local P_Key %#04x; packet P_Key %#04x", q.config.PKey, p.PKey))
	}
	if len(p.Payload) > q.config.MTU || p.PSN > PSNMask {
		return failure(p.DestinationQPN, "InfiniBand packet exceeds the configured MTU or PSN width", nil)
	}
	if q.config.Type == UD {
		if p.Opcode != OpUDSendOnly {
			return failure(p.DestinationQPN, "connected packet addressed to a UD queue pair", nil)
		}
		return e.receiveUD(q, p)
	}
	peerMatches := p.SourceLID == q.config.DestinationLID
	if q.config.Route.Present {
		peerMatches = p.Route.Present && p.Route.SourceGID == q.config.Route.DestinationGID && p.Route.DestinationGID == q.config.Route.SourceGID && (q.config.DestinationLID == 0 || p.SourceLID == q.config.DestinationLID)
	} else if p.Route.Present {
		peerMatches = false
	}
	if p.Opcode == OpUDSendOnly || !peerMatches {
		return failure(p.DestinationQPN, "InfiniBand connected peer does not match", fmt.Errorf("expected source LID %#04x; actual source LID %#04x; opcode %#02x", q.config.DestinationLID, p.SourceLID, p.Opcode))
	}
	if q.config.Type == UC {
		return e.receiveUC(q, p)
	}
	if isUCOpcode(p.Opcode) {
		return failure(q.config.QPN, "unreliable packet addressed to an RC queue pair", nil)
	}
	if p.Opcode == OpAtomicACK {
		return e.receiveAtomicResponse(q, p)
	}
	if p.Opcode == OpACK {
		return e.receiveACK(q, p)
	}
	if p.Opcode >= OpReadResponseFirst && p.Opcode <= OpReadResponseOnly {
		return e.receiveReadResponse(q, p)
	}
	if len(e.packets) >= e.config.PacketQueue {
		return failure(p.DestinationQPN, "InfiniBand response packet queue is full", ErrCapacity)
	}
	if p.PSN != q.receivePSN {
		if beforePSN(p.PSN, q.receivePSN) {
			if p.Opcode == OpCompareSwap || p.Opcode == OpFetchAdd {
				if q.atomicReply != nil && sameAtomic(q.atomicReply.request, p) {
					e.packets = append(e.packets, q.atomicReply.response)
					return nil
				}
				e.ack(q, p, q.receivePSN, AckSequence)
				return nil
			}
			if p.Opcode == OpReadRequest && q.reply != nil && sameRead(q.reply.request, p) {
				q.reply.next = 0
				return e.progress()
			}
			if p.Opcode != OpReadRequest {
				e.ack(q, p, p.PSN, AckOK)
				return nil
			}
		}
		e.ack(q, p, q.receivePSN, AckSequence)
		return nil
	}
	q.atomicReply = nil
	if q.reply != nil {
		// A new in-order request acknowledges receipt of the previous read.
		e.buffered -= len(q.reply.data)
		q.reply = nil
	}
	switch p.Opcode {
	case OpSendFirst, OpSendMiddle, OpSendLast, OpSendOnly:
		return e.receiveSend(q, p)
	case OpWriteFirst, OpWriteMiddle, OpWriteLast, OpWriteOnly:
		return e.receiveWrite(q, p)
	case OpReadRequest:
		return e.receiveReadRequest(q, p)
	case OpCompareSwap, OpFetchAdd:
		return e.receiveAtomicRequest(q, p)
	default:
		return e.reject(q, p, AckInvalid, RemoteInvalidRequest, failure(q.config.QPN, "unsupported InfiniBand request opcode", fmt.Errorf("opcode %#x", p.Opcode)))
	}
}

func (e *Engine) receiveUD(q *queuePair, p Packet) error {
	if q.config.QPN != 0 && q.config.QKey != p.QKey {
		return failure(q.config.QPN, "InfiniBand UD Q_Key does not match", fmt.Errorf("expected Q_Key %#08x; actual Q_Key %#08x", q.config.QKey, p.QKey))
	}
	if len(q.receives) == 0 {
		return nil
	} // UD is lossy and does not emit RNR NAKs.
	if len(e.completions) >= e.config.CompletionQueue {
		return failure(q.config.QPN, "InfiniBand completion queue overflow", nil)
	}
	r := q.receives[0]
	if err := e.scatterUD(q, r, p); err != nil {
		q.receives = q.receives[1:]
		status := LocalProtectionError
		if errors.Is(err, ErrLocalLength) {
			status = LocalLengthError
		}
		return e.completion(Completion{QPN: q.config.QPN, WorkID: r.WorkID, Receive: true, Status: status, Err: err})
	}
	q.receives = q.receives[1:]
	return e.completion(Completion{QPN: q.config.QPN, WorkID: r.WorkID, Receive: true, Length: uint32(len(p.Payload)), SourceQPN: p.SourceQPN, SourceLID: p.SourceLID, Solicited: p.Solicited, GRH: p.Route.Present, ServiceLevel: p.Route.ServiceLevel})
}

func (e *Engine) ack(q *queuePair, request Packet, psn uint32, syndrome uint8) {
	p := e.basePacket(q)
	p.Opcode, p.PSN, p.Syndrome, p.MSN = OpACK, psn, syndrome, q.msn
	p.SourceGeneration, p.DestinationGeneration = request.DestinationGeneration, request.SourceGeneration
	p.Local = request.Local
	e.packets = append(e.packets, p)
}

func (e *Engine) reject(q *queuePair, p Packet, syndrome uint8, status Status, cause error) error {
	// This is a responder failure. It must not label an unrelated local send
	// with the remote request's error; remaining work is flushed instead.
	if q.incoming != nil && q.incoming.operation == Send {
		r := q.incoming.receive
		if err := e.completion(Completion{QPN: q.config.QPN, WorkID: r.WorkID, Receive: true, Status: status, Err: cause}); err != nil {
			return errors.Join(cause, err)
		}
		q.incoming = nil
	}
	if err := e.fail(q, Flushed, cause); err != nil {
		return errors.Join(cause, err)
	}
	e.ack(q, p, p.PSN, syndrome)
	return cause
}

func (e *Engine) receiveACK(q *queuePair, p Packet) error {
	if len(q.sends) == 0 {
		return nil
	}
	w := q.sends[0]
	if w.packet == nil || p.PSN != w.packet.PSN {
		return nil
	}
	if p.Syndrome&0xe0 == 0x20 {
		if q.config.RNRRetry != 7 && w.rnrRetries >= q.config.RNRRetry {
			return e.fail(q, RNRRetryExceeded, failure(q.config.QPN, "InfiniBand receiver-not-ready retry limit exceeded", nil))
		}
		if w.rnrRetries < 7 {
			w.rnrRetries++
		}
		w.rnrWait = true
		w.deadline = e.now.Add(rnrDuration(p.Syndrome & 31))
		return nil
	}
	if p.Syndrome == AckSequence {
		w.deadline = e.now
		return nil
	}
	if p.Syndrome&0xe0 == 0x60 {
		status := RemoteOperationError
		if p.Syndrome == AckAccess {
			status = RemoteAccessError
		} else if p.Syndrome == AckInvalid {
			status = RemoteInvalidRequest
		}
		return e.fail(q, status, failure(q.config.QPN, "InfiniBand peer rejected the work request", fmt.Errorf("NAK syndrome %#x", p.Syndrome)))
	}
	if p.Syndrome&0xe0 != 0 || w.request.Operation >= Read {
		return failure(q.config.QPN, "unexpected InfiniBand acknowledgement", nil)
	}
	w.offset += uint32(len(w.packet.Payload))
	q.sendPSN = nextPSN(q.sendPSN)
	w.packet = nil
	w.retries, w.rnrRetries, w.rnrWait = 0, 0, false
	if w.offset == w.length {
		if err := e.finishSend(q); err != nil {
			return err
		}
	}
	return e.progress()
}

func (e *Engine) receiveSend(q *queuePair, p Packet) error {
	first := p.Opcode == OpSendFirst || p.Opcode == OpSendOnly
	last := p.Opcode == OpSendLast || p.Opcode == OpSendOnly
	if !last && len(p.Payload) != q.config.MTU {
		return e.reject(q, p, AckInvalid, RemoteInvalidRequest, failure(q.config.QPN, "short nonfinal InfiniBand SEND packet", nil))
	}
	if first {
		if q.incoming != nil {
			return e.reject(q, p, AckInvalid, RemoteInvalidRequest, failure(q.config.QPN, "overlapping InfiniBand messages", nil))
		}
		if len(q.receives) == 0 {
			e.ack(q, p, p.PSN, AckRNR|q.config.RNRTimeout)
			return nil
		}
		q.incoming = &incoming{operation: Send, receive: q.receives[0]}
		q.receives[0] = ReceiveRequest{}
		q.receives = q.receives[1:]
	}
	r := q.incoming
	if r == nil || r.operation != Send {
		return e.reject(q, p, AckInvalid, RemoteInvalidRequest, failure(q.config.QPN, "InfiniBand SEND continuation has no active message", nil))
	}
	if err := e.scatter(q, r.receive.SGEs, r.offset, p.Payload); err != nil {
		status := LocalProtectionError
		syndrome := byte(AckOperation)
		if errors.Is(err, ErrLocalLength) {
			status = LocalLengthError
			syndrome = AckInvalid
		}
		return e.reject(q, p, syndrome, status, err)
	}
	r.offset += uint32(len(p.Payload))
	if last {
		if err := e.completion(Completion{QPN: q.config.QPN, WorkID: r.receive.WorkID, Receive: true, Length: r.offset, SourceQPN: q.config.DestinationQPN, SourceLID: p.SourceLID, Solicited: p.Solicited}); err != nil {
			return err
		}
		q.incoming = nil
		q.msn = nextPSN(q.msn)
	}
	q.receivePSN = nextPSN(q.receivePSN)
	e.ack(q, p, p.PSN, AckOK)
	return nil
}

func (e *Engine) receiveWrite(q *queuePair, p Packet) error {
	first := p.Opcode == OpWriteFirst || p.Opcode == OpWriteOnly
	last := p.Opcode == OpWriteLast || p.Opcode == OpWriteOnly
	if !q.config.RemoteWrite {
		return e.reject(q, p, AckAccess, RemoteAccessError, failure(q.config.QPN, "InfiniBand queue pair does not permit remote writes", nil))
	}
	if first {
		if q.incoming != nil || p.Length > uint32(e.config.MaxMessage) || p.RemoteAddress > math.MaxUint64-uint64(p.Length) {
			return e.reject(q, p, AckInvalid, RemoteInvalidRequest, failure(q.config.QPN, "invalid InfiniBand RDMA WRITE range or sequence", nil))
		}
		if err := e.memory.Validate(q.config.PD, p.RemoteKey, p.RemoteAddress, p.Length, RemoteWrite); err != nil {
			return e.reject(q, p, AckAccess, RemoteAccessError, failure(q.config.QPN, "InfiniBand remote write access was rejected", err))
		}
		q.incoming = &incoming{operation: Write, address: p.RemoteAddress, key: p.RemoteKey, length: p.Length}
	}
	r := q.incoming
	if r == nil || r.operation != Write || uint64(r.offset)+uint64(len(p.Payload)) > uint64(r.length) || last != (r.offset+uint32(len(p.Payload)) == r.length) || !last && len(p.Payload) != q.config.MTU {
		return e.reject(q, p, AckInvalid, RemoteInvalidRequest, failure(q.config.QPN, "invalid InfiniBand RDMA WRITE segment", nil))
	}
	if err := e.memory.Write(q.config.PD, r.key, r.address+uint64(r.offset), p.Payload, true); err != nil {
		return e.reject(q, p, AckAccess, RemoteAccessError, failure(q.config.QPN, "InfiniBand remote write DMA failed", err))
	}
	r.offset += uint32(len(p.Payload))
	if last {
		q.incoming = nil
		q.msn = nextPSN(q.msn)
	}
	q.receivePSN = nextPSN(q.receivePSN)
	e.ack(q, p, p.PSN, AckOK)
	return nil
}

func sameRead(a, b Packet) bool {
	return a.Route == b.Route && a.Local == b.Local && a.SourceGeneration == b.SourceGeneration && a.DestinationGeneration == b.DestinationGeneration && a.PSN == b.PSN && a.RemoteAddress == b.RemoteAddress && a.RemoteKey == b.RemoteKey && a.Length == b.Length
}

func (e *Engine) receiveReadRequest(q *queuePair, p Packet) error {
	if !q.config.RemoteRead {
		return e.reject(q, p, AckAccess, RemoteAccessError, failure(q.config.QPN, "InfiniBand queue pair does not permit remote reads", nil))
	}
	if q.incoming != nil || len(p.Payload) != 0 || p.Length > uint32(e.config.MaxMessage) || p.RemoteAddress > math.MaxUint64-uint64(p.Length) {
		return e.reject(q, p, AckInvalid, RemoteInvalidRequest, failure(q.config.QPN, "invalid InfiniBand RDMA READ range or sequence", nil))
	}
	if e.buffered+int(p.Length) > e.config.MaxQueuedBytes {
		return e.reject(q, p, AckOperation, RemoteOperationError, failure(q.config.QPN, "InfiniBand read-response buffer limit exceeded", nil))
	}
	if err := e.memory.Validate(q.config.PD, p.RemoteKey, p.RemoteAddress, p.Length, RemoteRead); err != nil {
		return e.reject(q, p, AckAccess, RemoteAccessError, failure(q.config.QPN, "InfiniBand remote read access was rejected", err))
	}
	data := make([]byte, p.Length)
	if err := e.memory.Read(q.config.PD, p.RemoteKey, p.RemoteAddress, data, true); err != nil {
		return e.reject(q, p, AckAccess, RemoteAccessError, failure(q.config.QPN, "InfiniBand remote read DMA failed", err))
	}
	count := max(1, (len(data)+q.config.MTU-1)/q.config.MTU)
	q.reply = &readReply{request: p, data: data, count: count}
	e.buffered += len(data)
	q.receivePSN = (p.PSN + uint32(count)) & PSNMask
	q.msn = nextPSN(q.msn)
	return e.progress()
}

func (e *Engine) receiveReadResponse(q *queuePair, p Packet) error {
	if len(q.sends) == 0 {
		return nil
	}
	w := q.sends[0]
	// A delayed response from the completed READ can arrive after a queued
	// SEND/WRITE/atomic has started. Ignore its retired PSN before checking
	// the current operation, just as duplicate atomic/ACK responses do.
	if w.packet != nil && beforePSN(p.PSN, w.packet.PSN) {
		return nil
	}
	if w.packet == nil || w.request.Operation != Read {
		return failure(q.config.QPN, "unexpected InfiniBand RDMA READ response", nil)
	}
	if p.PSN != w.readPSN {
		return nil
	} // Retransmission restarts the saved request.
	first := p.Opcode == OpReadResponseFirst || p.Opcode == OpReadResponseOnly
	last := p.Opcode == OpReadResponseLast || p.Opcode == OpReadResponseOnly
	if first != (w.offset == 0) || (p.Opcode != OpReadResponseMiddle && p.Syndrome&0xe0 != 0) || uint64(w.offset)+uint64(len(p.Payload)) > uint64(w.length) || last != (w.offset+uint32(len(p.Payload)) == w.length) || !last && len(p.Payload) != q.config.MTU {
		return e.fail(q, RemoteOperationError, failure(q.config.QPN, "invalid InfiniBand RDMA READ response sequence", nil))
	}
	if err := e.scatter(q, w.request.SGEs, w.offset, p.Payload); err != nil {
		return e.fail(q, LocalProtectionError, err)
	}
	w.offset += uint32(len(p.Payload))
	w.readPSN = nextPSN(w.readPSN)
	w.armACKTimeout(e.now, q.config.Timeout)
	w.retries = 0
	if last {
		q.sendPSN = w.readPSN
		if err := e.finishSend(q); err != nil {
			return err
		}
	}
	return e.progress()
}

// scatter validates every segment touched by this packet before the first DMA.
func (e *Engine) scatter(q *queuePair, sges []SGE, offset uint32, data []byte) error {
	var capacity uint64
	for _, s := range sges {
		capacity += uint64(s.Length)
	}
	if uint64(offset)+uint64(len(data)) > capacity {
		return failure(q.config.QPN, "InfiniBand receive buffer is too short", ErrLocalLength)
	}
	for pass := 0; pass < 2; pass++ {
		left, skip, at := len(data), uint64(offset), 0
		for _, s := range sges {
			if skip >= uint64(s.Length) {
				skip -= uint64(s.Length)
				continue
			}
			n := min(left, int(uint64(s.Length)-skip))
			if n == 0 {
				break
			}
			var err error
			if pass == 0 {
				if s.Address > math.MaxUint64-skip || s.Address+skip > math.MaxUint64-uint64(n) {
					return failure(q.config.QPN, "InfiniBand receive memory address overflows", ErrLocalProtection)
				}
				err = e.memory.Validate(q.config.PD, s.Key, s.Address+skip, uint32(n), LocalWrite)
			} else {
				err = e.memory.Write(q.config.PD, s.Key, s.Address+skip, data[at:at+n], false)
			}
			if err != nil {
				return failure(q.config.QPN, "InfiniBand receive DMA failed", err)
			}
			left -= n
			at += n
			skip = 0
			if left == 0 {
				break
			}
		}
	}
	return nil
}

// AETH timer table from Linux v6.12 drivers/infiniband/sw/rdmavt/qp.c.
func rnrDuration(code uint8) time.Duration {
	table := [...]uint32{655360, 10, 20, 30, 40, 60, 80, 120, 160, 240, 320, 480, 640, 960, 1280, 1920, 2560, 3840, 5120, 7680, 10240, 15360, 20480, 30720, 40960, 61440, 81920, 122880, 163840, 245760, 327680, 491520}
	return time.Duration(table[code&31]) * time.Microsecond
}
