// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package transport

import "encoding/binary"

// AtomicMemory performs an indivisible HCA-scoped read/modify/write on the
// frontend thread. It must validate remote atomic permission independently of
// remote read/write permissions and preserve DMA errors.
type AtomicMemory interface {
	Atomic(pd, key uint32, address, compare, swapAdd uint64, fetchAdd bool) (uint64, error)
}

type atomicReply struct {
	request, response Packet
}

func sameAtomic(a, b Packet) bool {
	return a.Opcode == b.Opcode && a.PSN == b.PSN && a.RemoteAddress == b.RemoteAddress &&
		a.RemoteKey == b.RemoteKey && a.Compare == b.Compare && a.SwapAdd == b.SwapAdd &&
		a.SourceGeneration == b.SourceGeneration && a.DestinationGeneration == b.DestinationGeneration &&
		a.SourceLID == b.SourceLID && a.DestinationLID == b.DestinationLID && a.Route == b.Route &&
		a.PKey == b.PKey && a.Local == b.Local
}

func (e *Engine) receiveAtomicRequest(q *queuePair, p Packet) error {
	if q.incoming != nil || p.RemoteAddress&7 != 0 || len(p.Payload) != 0 {
		return e.reject(q, p, AckInvalid, RemoteInvalidRequest, failure(q.config.QPN, "invalid InfiniBand atomic request", nil))
	}
	if !q.config.RemoteAtomic {
		return e.reject(q, p, AckAccess, RemoteAccessError, failure(q.config.QPN, "InfiniBand queue pair denies remote atomic access", nil))
	}
	memory, ok := e.memory.(AtomicMemory)
	if !ok {
		return e.reject(q, p, AckOperation, RemoteOperationError, failure(q.config.QPN, "InfiniBand memory provider does not implement atomics", nil))
	}
	old, err := memory.Atomic(q.config.PD, p.RemoteKey, p.RemoteAddress, p.Compare, p.SwapAdd, p.Opcode == OpFetchAdd)
	if err != nil {
		return e.reject(q, p, AckAccess, RemoteAccessError, failure(q.config.QPN, "InfiniBand remote atomic memory access failed", err))
	}
	q.receivePSN = nextPSN(q.receivePSN)
	q.msn = nextPSN(q.msn)
	response := e.basePacket(q)
	response.Opcode, response.PSN = OpAtomicACK, p.PSN
	response.Syndrome, response.MSN, response.AtomicResult = AckOK, q.msn, old
	response.SourceGeneration, response.DestinationGeneration = p.DestinationGeneration, p.SourceGeneration
	response.Local = p.Local
	q.atomicReply = &atomicReply{request: p, response: response}
	e.packets = append(e.packets, response)
	return nil
}

func (e *Engine) receiveAtomicResponse(q *queuePair, p Packet) error {
	if len(q.sends) == 0 {
		return nil
	}
	w := q.sends[0]
	if w.packet == nil || p.PSN != w.packet.PSN {
		return nil
	}
	if w.request.Operation < CompareSwap || w.request.Operation > FetchAdd || p.Syndrome&0xe0 != 0 || len(p.Payload) != 0 {
		return failure(q.config.QPN, "unexpected InfiniBand atomic response", nil)
	}
	var data [8]byte
	binary.LittleEndian.PutUint64(data[:], p.AtomicResult)
	if err := e.scatter(q, w.request.SGEs, 0, data[:]); err != nil {
		return e.fail(q, LocalProtectionError, failure(q.config.QPN, "InfiniBand atomic result DMA failed", err))
	}
	q.sendPSN = nextPSN(q.sendPSN)
	if err := e.finishSend(q); err != nil {
		return err
	}
	return e.progress()
}
