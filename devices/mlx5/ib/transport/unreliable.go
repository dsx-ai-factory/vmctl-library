// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package transport

import (
	"errors"
	"fmt"
	"math"
	"slices"
)

func isUCOpcode(op uint8) bool {
	switch op {
	case OpUCSendFirst, OpUCSendMiddle, OpUCSendLast, OpUCSendOnly,
		OpUCWriteFirst, OpUCWriteMiddle, OpUCWriteLast, OpUCWriteOnly:
		return true
	}
	return false
}

// progressUC emits one segment per scheduler pass. A UC completion reports
// local transmission, not remote delivery: no packet is retained for ACK/retry.
func (e *Engine) progressUC(q *queuePair, w *sendWork, p Packet) error {
	end := min(w.offset+uint32(q.config.MTU), w.length)
	p.Payload = slices.Clone(w.data[w.offset:end])
	p.Opcode = OpUCSendMiddle
	if w.offset == 0 && end == w.length {
		p.Opcode = OpUCSendOnly
	} else if w.offset == 0 {
		p.Opcode = OpUCSendFirst
	} else if end == w.length {
		p.Opcode = OpUCSendLast
	}
	if w.request.Operation == Write {
		p.Opcode += OpUCWriteFirst - OpUCSendFirst
		p.RemoteAddress, p.RemoteKey, p.Length = w.request.RemoteAddress, w.request.RemoteKey, w.length
	}
	p.AckRequest = false
	e.packets = append(e.packets, p)
	w.offset = end
	q.sendPSN = nextPSN(q.sendPSN)
	if end == w.length {
		return e.finishSend(q)
	}
	return nil
}

// discardUCMessage keeps a private receive WR available after a lost or invalid
// message. Its partially written buffer has no completion and may be overwritten
// by the next message. UC has no remote acknowledgement or retransmission.
// This is the non-SRQ receive model; shared receive queues are not implemented.
func discardUCMessage(q *queuePair) {
	if q.incoming != nil && q.incoming.operation == Send {
		q.receives = append([]ReceiveRequest{q.incoming.receive}, q.receives...)
	}
	q.incoming = nil
}

func (e *Engine) receiveUC(q *queuePair, p Packet) error {
	if !isUCOpcode(p.Opcode) {
		return failure(q.config.QPN, "non-UC opcode addressed to an InfiniBand UC queue pair", fmt.Errorf("opcode %#x", p.Opcode))
	}
	first := p.Opcode == OpUCSendFirst || p.Opcode == OpUCSendOnly || p.Opcode == OpUCWriteFirst || p.Opcode == OpUCWriteOnly
	last := p.Opcode == OpUCSendLast || p.Opcode == OpUCSendOnly || p.Opcode == OpUCWriteLast || p.Opcode == OpUCWriteOnly
	operation := Send
	if p.Opcode >= OpUCWriteFirst {
		operation = Write
	}
	// A sequence gap discards the unfinished message. Continuations cannot
	// restart it; a FIRST/ONLY packet establishes a new expected PSN, even
	// when its PSN is older. This matches Linux RXE's UC check_psn handling:
	// UC has no duplicate suppression or ACK/sequence-error NAK exchange.
	if p.PSN != q.receivePSN {
		discardUCMessage(q)
		if !first {
			return nil
		}
	}
	if first {
		discardUCMessage(q)
	} else if q.incoming == nil || q.incoming.operation != operation {
		discardUCMessage(q)
		return nil
	}
	if !last && len(p.Payload) != q.config.MTU {
		discardUCMessage(q)
		return nil
	}
	if operation == Write {
		return e.receiveUCWrite(q, p, first, last)
	}
	if first {
		if len(q.receives) == 0 {
			return nil // UC drops messages rather than sending RNR.
		}
		q.incoming = &incoming{operation: Send, receive: q.receives[0]}
		q.receives[0] = ReceiveRequest{}
		q.receives = q.receives[1:]
	}
	r := q.incoming
	if uint64(r.offset)+uint64(len(p.Payload)) > uint64(e.config.MaxMessage) {
		discardUCMessage(q)
		return nil
	}
	if err := e.scatter(q, r.receive.SGEs, r.offset, p.Payload); err != nil {
		if errors.Is(err, ErrLocalLength) {
			discardUCMessage(q)
			return nil
		}
		// Local key/DMA errors still fail the responder's receive queue; they
		// must not send a NAK or change the remote sender's successful CQE.
		return e.fail(q, LocalProtectionError, err)
	}
	r.offset += uint32(len(p.Payload))
	if last {
		if err := e.completion(Completion{QPN: q.config.QPN, WorkID: r.receive.WorkID, Receive: true, Length: r.offset,
			SourceQPN: q.config.DestinationQPN, SourceLID: p.SourceLID, Solicited: p.Solicited, ServiceLevel: p.Route.ServiceLevel}); err != nil {
			return err
		}
		q.incoming = nil
		q.msn = nextPSN(q.msn)
	}
	q.receivePSN = nextPSN(p.PSN)
	return nil
}

func (e *Engine) receiveUCWrite(q *queuePair, p Packet, first, last bool) error {
	if !q.config.RemoteWrite {
		discardUCMessage(q)
		return nil
	}
	if first {
		if p.Length > uint32(e.config.MaxMessage) || p.RemoteAddress > math.MaxUint64-uint64(p.Length) {
			return nil
		}
		if err := e.memory.Validate(q.config.PD, p.RemoteKey, p.RemoteAddress, p.Length, RemoteWrite); err != nil {
			return failure(q.config.QPN, "InfiniBand UC remote write access was rejected", err)
		}
		q.incoming = &incoming{operation: Write, address: p.RemoteAddress, key: p.RemoteKey, length: p.Length}
	}
	r := q.incoming
	if uint64(r.offset)+uint64(len(p.Payload)) > uint64(r.length) || last != (uint64(r.offset)+uint64(len(p.Payload)) == uint64(r.length)) {
		discardUCMessage(q)
		return nil
	}
	if err := e.memory.Write(q.config.PD, r.key, r.address+uint64(r.offset), p.Payload, true); err != nil {
		discardUCMessage(q)
		return failure(q.config.QPN, "InfiniBand UC remote write DMA failed", err)
	}
	r.offset += uint32(len(p.Payload))
	if last {
		q.incoming = nil
		q.msn = nextPSN(q.msn)
	}
	q.receivePSN = nextPSN(p.PSN)
	return nil
}
