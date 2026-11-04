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

type sendWork struct {
	request    SendRequest
	data       []byte
	length     uint32
	offset     uint32
	packet     *Packet
	deadline   time.Time
	retries    uint8
	rnrRetries uint8
	readPSN    uint32
	rnrWait    bool
}

func (w *sendWork) armACKTimeout(now time.Time, timeout time.Duration) {
	w.deadline = time.Time{}
	if timeout != 0 {
		w.deadline = now.Add(timeout)
	}
}

type incoming struct {
	operation Operation
	receive   ReceiveRequest
	offset    uint32
	address   uint64
	key       uint32
	length    uint32
}

type readReply struct {
	request Packet
	data    []byte
	next    int
	count   int
}

type queuePair struct {
	config      QPConfig
	sendPSN     uint32
	receivePSN  uint32
	msn         uint32
	sends       []*sendWork
	receives    []ReceiveRequest
	incoming    *incoming
	reply       *readReply
	atomicReply *atomicReply
}

// Engine uses at most MaxQPs*(QueueDepth+1)*MaxMessage bytes for buffered data,
// in addition to bounded packet/completion queues. Defaults select a small lab
// profile. Nothing runs concurrently or accesses DMA from a timer goroutine.
type Engine struct {
	config      Config
	memory      Memory
	qps         map[uint32]*queuePair
	order       []uint32
	packets     []Packet
	completions []Completion
	now         time.Time
	buffered    int
	fault       error
	nextQueue   int
}

func New(config Config, memory Memory) (*Engine, error) {
	if memory == nil {
		return nil, failure(0, "InfiniBand transport requires guest memory", nil)
	}
	if config.MaxQPs == 0 {
		config.MaxQPs = 64
	}
	if config.QueueDepth == 0 {
		config.QueueDepth = 64
	}
	if config.MaxSGEs == 0 {
		config.MaxSGEs = 16
	}
	if config.MaxMessage == 0 {
		config.MaxMessage = 1 << 20
	}
	if config.PacketQueue == 0 {
		config.PacketQueue = 256
	}
	if config.CompletionQueue == 0 {
		config.CompletionQueue = 8192
	}
	if config.MaxQueuedBytes == 0 {
		config.MaxQueuedBytes = 8 << 20
	}
	if config.MaxQPs < 1 || config.MaxQPs > 1024 || config.QueueDepth < 1 || config.QueueDepth > 1024 || config.MaxSGEs < 1 || config.MaxSGEs > 64 || config.MaxMessage < 1 || config.MaxMessage > 1<<20 || config.PacketQueue < 1 || config.PacketQueue > 4096 || config.CompletionQueue < 1 || config.CompletionQueue > 1<<20 || config.MaxQueuedBytes < config.MaxMessage || config.MaxQueuedBytes > 256<<20 {
		return nil, failure(0, "invalid InfiniBand transport resource limits", nil)
	}
	config.GIDs = slices.Clone(config.GIDs)
	return &Engine{config: config, memory: memory, qps: make(map[uint32]*queuePair), now: time.Now()}, nil
}

func (e *Engine) SetLID(lid uint16) { e.config.LID = lid }

func (e *Engine) SetGIDs(gids [][16]byte) { e.config.GIDs = slices.Clone(gids) }

func validateQP(c QPConfig) error {
	if err := c.Route.Validate(); err != nil {
		return failure(c.QPN, "invalid InfiniBand queue-pair route", err)
	}
	if c.QPN > PSNMask || c.DestinationQPN > PSNMask || c.SendPSN > PSNMask || c.ReceivePSN > PSNMask || c.Type > UC || c.State > Error || !validMTU(c.MTU) || c.Retry > 7 || c.RNRRetry > 7 || c.Timeout < 0 || c.RNRTimeout > 31 {
		return failure(c.QPN, "invalid InfiniBand queue-pair configuration", nil)
	}
	return nil
}

func (e *Engine) CreateQP(c QPConfig) error {
	if err := validateQP(c); err != nil {
		return err
	}
	if c.State != Reset {
		return failure(c.QPN, "new InfiniBand queue pair must start in RESET", nil)
	}
	if _, exists := e.qps[c.QPN]; exists {
		return failure(c.QPN, "InfiniBand queue pair already exists", nil)
	}
	if len(e.qps) >= e.config.MaxQPs {
		return failure(c.QPN, "InfiniBand queue-pair capacity is exhausted", ErrCapacity)
	}
	e.qps[c.QPN] = &queuePair{config: c, sendPSN: c.SendPSN, receivePSN: c.ReceivePSN}
	e.order = append(e.order, c.QPN)
	return nil
}

func (e *Engine) QP(qpn uint32) (QPConfig, error) {
	q := e.qps[qpn]
	if q == nil {
		return QPConfig{}, failure(qpn, "InfiniBand queue pair does not exist", nil)
	}
	c := q.config
	c.SendPSN, c.ReceivePSN = q.sendPSN, q.receivePSN
	return c, nil
}

func (e *Engine) ModifyQP(c QPConfig) error {
	if err := validateQP(c); err != nil {
		return err
	}
	q := e.qps[c.QPN]
	if q == nil {
		return failure(c.QPN, "InfiniBand queue pair does not exist", nil)
	}
	old := q.config
	if c.Type != old.Type || c.PD != old.PD {
		return failure(c.QPN, "InfiniBand queue-pair type and protection domain are immutable", nil)
	}
	legal := c.State == Reset || c.State == Error || c.State == old.State || (old.State == Reset && c.State == Init) || (old.State == Init && c.State == RTR) || (old.State == RTR && c.State == RTS)
	if !legal {
		return failure(c.QPN, "invalid InfiniBand queue-pair state transition", fmt.Errorf("state %d to %d", old.State, c.State))
	}
	if c.State == Error {
		return e.fail(q, Flushed, failure(c.QPN, "InfiniBand queue pair entered ERROR", nil))
	}
	if c.State == Reset {
		e.discardPackets(c.QPN)
		e.discardCompletions(c.QPN)
		e.releaseBuffers(q)
		*q = queuePair{config: c, sendPSN: c.SendPSN, receivePSN: c.ReceivePSN}
		return nil
	}
	if len(q.sends) != 0 || q.incoming != nil || q.reply != nil {
		return failure(c.QPN, "cannot reconfigure an active InfiniBand queue pair", nil)
	}
	q.config = c
	if old.State != RTS {
		q.sendPSN = c.SendPSN
	}
	if old.State < RTR {
		q.receivePSN = c.ReceivePSN
	}
	return e.progress()
}

func (e *Engine) DestroyQP(qpn uint32) error {
	if e.qps[qpn] == nil {
		return failure(qpn, "InfiniBand queue pair does not exist", nil)
	}
	e.discardPackets(qpn)
	e.discardCompletions(qpn)
	e.releaseBuffers(e.qps[qpn])
	delete(e.qps, qpn)
	e.order = slices.DeleteFunc(e.order, func(n uint32) bool { return n == qpn })
	return nil
}

func (e *Engine) discardPackets(qpn uint32) {
	e.packets = slices.DeleteFunc(e.packets, func(p Packet) bool { return p.SourceQPN == qpn })
}

func (e *Engine) discardCompletions(qpn uint32) {
	e.completions = slices.DeleteFunc(e.completions, func(c Completion) bool { return c.QPN == qpn })
}

// Reset removes every volatile resource and buffered packet/completion.
func (e *Engine) Reset() {
	clear(e.qps)
	e.order = nil
	e.packets = nil
	e.completions = nil
	e.buffered = 0
	e.fault = nil
	e.nextQueue = 0
}

// Disconnect fails connected operations before a new authenticated peer session.
// UD retains its state and posted receives, including the kernel's MAD QPs.
// Accepted datagrams may be lost on link failure and complete locally as usual.
// The adapter must also discard its own pending/outgoing envelope buffers.
func (e *Engine) Disconnect() error {
	e.packets = nil
	var result error
	for _, n := range e.order {
		q := e.qps[n]
		if q.config.Type == UD {
			for len(q.sends) != 0 {
				if err := e.finishSend(q); err != nil {
					return errors.Join(result, err)
				}
				q.sendPSN = nextPSN(q.sendPSN)
			}
			continue
		}
		status := RetryExceeded
		if q.config.Type == UC {
			status = Flushed
		}
		result = errors.Join(result, e.fail(q, status, failure(n, "InfiniBand peer disconnected", nil)))
	}
	return result
}

func (e *Engine) validateSGEs(q *queuePair, sges []SGE, access Access) (uint32, error) {
	if len(sges) > e.config.MaxSGEs {
		return 0, failure(q.config.QPN, "InfiniBand scatter/gather limit exceeded", nil)
	}
	var length uint64
	for _, s := range sges {
		length += uint64(s.Length)
		if length > uint64(e.config.MaxMessage) {
			return 0, failure(q.config.QPN, "InfiniBand memory range exceeds its limit", nil)
		}
		if s.Address > math.MaxUint64-uint64(s.Length) {
			return 0, failure(q.config.QPN, "InfiniBand local memory address overflows", ErrLocalProtection)
		}
		if s.Length != 0 {
			if err := e.memory.Validate(q.config.PD, s.Key, s.Address, s.Length, access); err != nil {
				return 0, failure(q.config.QPN, "InfiniBand local memory access was rejected", errors.Join(ErrLocalProtection, err))
			}
		}
	}
	return uint32(length), nil
}

func (e *Engine) PostReceive(qpn uint32, r ReceiveRequest) error {
	if e.fault != nil {
		return e.fault
	}
	q := e.qps[qpn]
	if q == nil || q.config.State < Init || q.config.State == Error {
		return failure(qpn, "InfiniBand receive queue is not ready", nil)
	}
	if len(q.receives) >= e.config.QueueDepth {
		return failure(qpn, "InfiniBand receive queue is full", ErrCapacity)
	}
	// Admit bounded descriptors, then validate memory when an incoming packet
	// consumes them. Re-registration can change a key's PD/access after posting;
	// RC must report that failure to both the receiver and requesting peer.
	if len(r.SGEs) > e.config.MaxSGEs {
		return failure(qpn, "InfiniBand receive scatter/gather limit exceeded", nil)
	}
	var capacity uint64
	for _, s := range r.SGEs {
		capacity += uint64(s.Length)
	}
	if capacity > uint64(e.config.MaxMessage) {
		return failure(qpn, "InfiniBand receive memory range exceeds its limit", nil)
	}
	if r.ReserveGRH && q.config.Type != UD {
		return failure(qpn, "InfiniBand GRH reservation requires a UD queue pair", nil)
	}
	r.SGEs = slices.Clone(r.SGEs)
	q.receives = append(q.receives, r)
	return nil
}

func (e *Engine) PostSend(qpn uint32, r SendRequest) error {
	if e.fault != nil {
		return e.fault
	}
	q := e.qps[qpn]
	if q == nil || q.config.State != RTS {
		return failure(qpn, "InfiniBand send queue is not ready", nil)
	}
	if len(q.sends) >= e.config.QueueDepth {
		return failure(qpn, "InfiniBand send queue is full", ErrCapacity)
	}
	route := q.config.Route
	if q.config.Type == UD {
		route = r.Route
	}
	if err := route.Validate(); err != nil {
		return failure(qpn, "invalid InfiniBand send route", err)
	}
	if route.Present && !slices.Contains(e.config.GIDs, route.SourceGID) {
		return failure(qpn, "InfiniBand source GID is no longer assigned to the port", nil)
	}
	if r.Operation > FetchAdd || q.config.Type == UD && r.Operation != Send || q.config.Type == UC && r.Operation > Write || r.DestinationQPN > PSNMask {
		return failure(qpn, "unsupported InfiniBand work request", nil)
	}
	if r.Inline != nil && (r.Operation >= Read || len(r.SGEs) != 0) {
		return failure(qpn, "invalid inline InfiniBand work request", nil)
	}
	w := &sendWork{request: r}
	w.request.SGEs = slices.Clone(r.SGEs)
	if r.Inline != nil {
		if len(r.Inline) > e.config.MaxMessage {
			return failure(qpn, "inline InfiniBand message is too large", nil)
		}
		if e.buffered+len(r.Inline) > e.config.MaxQueuedBytes {
			return failure(qpn, "InfiniBand buffered-byte limit exceeded", ErrCapacity)
		}
		w.data = slices.Clone(r.Inline)
		w.request.Inline = nil
		w.length = uint32(len(w.data))
	} else {
		access := LocalRead
		if r.Operation >= Read {
			access = LocalWrite
		}
		length, err := e.validateSGEs(q, r.SGEs, access)
		if err != nil {
			return err
		}
		w.length = length
		if r.Operation < Read {
			if e.buffered+int(length) > e.config.MaxQueuedBytes {
				return failure(qpn, "InfiniBand buffered-byte limit exceeded", ErrCapacity)
			}
			w.data = make([]byte, length)
			var offset uint32
			for _, s := range r.SGEs {
				if s.Length != 0 {
					if err := e.memory.Read(q.config.PD, s.Key, s.Address, w.data[offset:offset+s.Length], false); err != nil {
						return failure(qpn, "InfiniBand send DMA failed", errors.Join(ErrLocalProtection, err))
					}
				}
				offset += s.Length
			}
		}
	}
	if r.Operation >= CompareSwap && (w.length != 8 || r.RemoteAddress&7 != 0) {
		return failure(qpn, "InfiniBand atomics require an eight-byte result and aligned remote address", nil)
	}
	if r.RemoteAddress > math.MaxUint64-uint64(w.length) {
		return failure(qpn, "InfiniBand remote address overflows", nil)
	}
	if q.config.Type == UD && int(w.length) > q.config.MTU {
		return failure(qpn, "UD datagram exceeds the path MTU", nil)
	}
	q.sends = append(q.sends, w)
	e.buffered += len(w.data)
	return e.progress()
}

func (e *Engine) NextPacket() (Packet, bool) {
	if len(e.packets) == 0 {
		return Packet{}, false
	}
	p := e.packets[0]
	p.Payload = slices.Clone(p.Payload)
	e.packets[0] = Packet{}
	e.packets = e.packets[1:]
	return p, true
}

// NextLocalPacket lets the adapter service local-port traffic even while a
// cable packet is backpressured. The scan is bounded by Config.PacketQueue.
func (e *Engine) NextLocalPacket() (Packet, bool) {
	return e.nextRoutedPacket(true)
}

// NextRemotePacket never removes local traffic that exhausted its frontend
// service budget. Such packets must not escape through the external cable.
func (e *Engine) NextRemotePacket() (Packet, bool) {
	return e.nextRoutedPacket(false)
}

func (e *Engine) nextRoutedPacket(local bool) (Packet, bool) {
	for i, p := range e.packets {
		if p.Local == local {
			p.Payload = slices.Clone(p.Payload)
			e.packets = slices.Delete(e.packets, i, i+1)
			return p, true
		}
	}
	return Packet{}, false
}

func (e *Engine) NextCompletion() (Completion, bool) {
	if len(e.completions) == 0 {
		return Completion{}, false
	}
	c := e.completions[0]
	e.completions[0] = Completion{}
	e.completions = e.completions[1:]
	return c, true
}

// CanTransmit reports whether a saved adapter packet still belongs to a live
// transmitter. A responder's terminal NAK is the only packet emitted in ERROR.
func (e *Engine) CanTransmit(p Packet) bool {
	q := e.qps[p.SourceQPN]
	if q == nil {
		return false
	}
	if q.config.State == Error {
		return p.Opcode == OpACK && p.Syndrome&0xe0 == 0x60
	}
	return q.config.State == RTR || q.config.State == RTS
}

// RejectWork retires a descriptor rejected by the adapter after flushing older
// accepted work. All completions share one queue, preserving SQ/RQ order even
// when the guest CQ is temporarily unavailable. The rejected work is accepted
// for retirement only if this method returns nil.
func (e *Engine) RejectWork(c Completion) error {
	q := e.qps[c.QPN]
	if q == nil || q.config.State == Error || c.Status == Success || c.Status == Flushed {
		return failure(c.QPN, "invalid InfiniBand rejected-work completion", nil)
	}
	if err := e.fail(q, Flushed, c.Err); err != nil {
		return err
	}
	return e.completion(c)
}

// FlushWork queues the completion for a descriptor observed after its QP has
// failed. It follows all previously queued successes, errors, and flushes.
func (e *Engine) FlushWork(c Completion) error {
	q := e.qps[c.QPN]
	if q == nil || q.config.State != Error || c.Status != Flushed {
		return failure(c.QPN, "invalid InfiniBand flushed-work completion", nil)
	}
	return e.completion(c)
}

// Pending reports work that requires frontend polling or packet delivery.
func (e *Engine) Pending() bool {
	if e.fault != nil {
		return false
	}
	if len(e.packets) != 0 {
		return true
	}
	for _, q := range e.qps {
		if len(q.sends) != 0 || q.reply != nil && q.reply.next < q.reply.count {
			return true
		}
	}
	return false
}

func (e *Engine) completion(c Completion) error {
	if len(e.completions) >= e.config.CompletionQueue {
		e.fault = failure(c.QPN, "InfiniBand completion queue overflow", c.Err)
		return e.fault
	}
	e.completions = append(e.completions, c)
	return nil
}

func (e *Engine) basePacket(q *queuePair) Packet {
	return Packet{SourceLID: e.config.LID, SourceQPN: q.config.QPN, DestinationLID: q.config.DestinationLID, DestinationQPN: q.config.DestinationQPN, PSN: q.sendPSN, PKey: q.config.PKey, Route: q.config.Route}
}

func (e *Engine) progress() error {
	count := len(e.order)
	if count == 0 {
		return nil
	}
	start := e.nextQueue % count
	for visit := 0; visit < count; visit++ {
		index := (start + visit) % count
		n := e.order[index]
		q := e.qps[n]
		if q.config.State < RTR || q.config.State == Error {
			continue
		}
		// Limit each queue to one packet per pass to preserve fairness.
		if q.reply != nil && q.reply.next < q.reply.count && len(e.packets) < e.config.PacketQueue {
			r := q.reply
			offset := r.next * q.config.MTU
			end := min(offset+q.config.MTU, len(r.data))
			p := e.basePacket(q)
			p.SourceGeneration, p.DestinationGeneration = r.request.DestinationGeneration, r.request.SourceGeneration
			p.Local = r.request.Local
			p.PSN = (r.request.PSN + uint32(r.next)) & PSNMask
			p.Opcode = OpReadResponseMiddle
			if r.count == 1 {
				p.Opcode = OpReadResponseOnly
			} else if r.next == 0 {
				p.Opcode = OpReadResponseFirst
			} else if r.next+1 == r.count {
				p.Opcode = OpReadResponseLast
			}
			p.Syndrome, p.MSN = AckOK, q.msn
			p.Payload = slices.Clone(r.data[offset:end])
			e.packets = append(e.packets, p)
			r.next++
			e.nextQueue = (index + 1) % count
			continue
		}
		if q.config.State != RTS || len(q.sends) == 0 || len(e.packets) >= e.config.PacketQueue {
			continue
		}
		w := q.sends[0]
		if w.packet != nil {
			continue
		}
		p := e.basePacket(q)
		p.SourceGeneration, p.DestinationGeneration = w.request.SourceGeneration, w.request.DestinationGeneration
		p.Local = w.request.Local
		p.Solicited = w.request.Solicited
		if q.config.Type == UD {
			p.Opcode = OpUDSendOnly
			p.Route = w.request.Route
			p.DestinationLID, p.DestinationQPN = w.request.DestinationLID, w.request.DestinationQPN
			p.QKey = w.request.QKey
			if p.QKey&0x80000000 != 0 {
				p.QKey = q.config.QKey
			}
			p.Payload = w.data
			e.packets = append(e.packets, p)
			e.nextQueue = (index + 1) % count
			q.sendPSN = nextPSN(q.sendPSN)
			if err := e.finishSend(q); err != nil {
				return err
			}
			continue
		}
		if q.config.Type == UC {
			if err := e.progressUC(q, w, p); err != nil {
				return err
			}
			e.nextQueue = (index + 1) % count
			continue
		}
		p.AckRequest = true
		if w.request.Operation >= CompareSwap {
			p.Opcode = OpCompareSwap
			if w.request.Operation == FetchAdd {
				p.Opcode = OpFetchAdd
			}
			p.RemoteAddress, p.RemoteKey = w.request.RemoteAddress, w.request.RemoteKey
			p.Compare, p.SwapAdd = w.request.Compare, w.request.SwapAdd
		} else if w.request.Operation == Read {
			p.Opcode, p.RemoteAddress, p.RemoteKey, p.Length = OpReadRequest, w.request.RemoteAddress, w.request.RemoteKey, w.length
			w.readPSN = q.sendPSN
		} else {
			end := min(w.offset+uint32(q.config.MTU), w.length)
			p.Payload = slices.Clone(w.data[w.offset:end])
			p.Opcode = OpSendMiddle
			if w.offset == 0 && end == w.length {
				p.Opcode = OpSendOnly
			} else if w.offset == 0 {
				p.Opcode = OpSendFirst
			} else if end == w.length {
				p.Opcode = OpSendLast
			}
			if w.request.Operation == Write {
				p.Opcode += OpWriteFirst
				p.RemoteAddress, p.RemoteKey, p.Length = w.request.RemoteAddress, w.request.RemoteKey, w.length
			}
		}
		w.packet = &p
		w.armACKTimeout(e.now, q.config.Timeout)
		e.packets = append(e.packets, p)
		e.nextQueue = (index + 1) % count
	}
	return nil
}

func (e *Engine) finishSend(q *queuePair) error {
	w := q.sends[0]
	if w.request.Signaled {
		if err := e.completion(Completion{QPN: q.config.QPN, WorkID: w.request.WorkID, Operation: w.request.Operation, Length: w.length}); err != nil {
			return err
		}
	}
	q.sends[0] = nil
	q.sends = q.sends[1:]
	e.buffered -= len(w.data)
	return nil
}

// Tick advances retry deadlines and schedules bounded work. Timers never touch
// memory outside this call, and backwards clock changes are rejected.
func (e *Engine) Tick(now time.Time) error {
	if e.fault != nil {
		return e.fault
	}
	if now.Before(e.now) {
		return failure(0, "InfiniBand transport clock moved backwards", nil)
	}
	e.now = now
	for _, n := range e.order {
		q := e.qps[n]
		if q.config.State != RTS || len(q.sends) == 0 {
			continue
		}
		w := q.sends[0]
		// A zero deadline disables only ACK timeout retransmission. RNR and
		// sequence NAKs set their own deadline even when ACK timeout is zero.
		if w.packet == nil || w.deadline.IsZero() || now.Before(w.deadline) {
			continue
		}
		if !w.rnrWait && w.retries >= q.config.Retry {
			if err := e.fail(q, RetryExceeded, failure(n, "InfiniBand acknowledgement retry limit exceeded", nil)); err != nil {
				return err
			}
			continue
		}
		if len(e.packets) >= e.config.PacketQueue {
			continue
		}
		if !w.rnrWait {
			w.retries++
		}
		w.rnrWait = false
		w.armACKTimeout(now, q.config.Timeout)
		e.packets = append(e.packets, *w.packet)
	}
	return e.progress()
}

func (e *Engine) fail(q *queuePair, status Status, cause error) error {
	q.config.State = Error
	e.discardPackets(q.config.QPN)
	var result error
	for i, w := range q.sends {
		st := status
		if i > 0 {
			st = Flushed
		}
		result = errors.Join(result, e.completion(Completion{QPN: q.config.QPN, WorkID: w.request.WorkID, Operation: w.request.Operation, Status: st, Err: cause}))
	}
	if q.incoming != nil && q.incoming.operation == Send {
		receiveStatus := Flushed
		if status == LocalLengthError || status == LocalProtectionError || status == LocalQPError {
			receiveStatus = status
		}
		result = errors.Join(result, e.completion(Completion{QPN: q.config.QPN, WorkID: q.incoming.receive.WorkID, Receive: true, Status: receiveStatus, Err: cause}))
	}
	for _, r := range q.receives {
		result = errors.Join(result, e.completion(Completion{QPN: q.config.QPN, WorkID: r.WorkID, Receive: true, Status: Flushed, Err: cause}))
	}
	e.releaseBuffers(q)
	q.sends, q.receives, q.incoming, q.reply = nil, nil, nil, nil
	q.atomicReply = nil
	return result
}

func (e *Engine) releaseBuffers(q *queuePair) {
	for _, w := range q.sends {
		e.buffered -= len(w.data)
	}
	if q.reply != nil {
		e.buffered -= len(q.reply.data)
	}
}
