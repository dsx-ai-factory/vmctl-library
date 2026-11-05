// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package eswitch

import (
	"encoding/binary"
	"errors"
	"fmt"
	"log"
	"sort"

	"github.com/nvidia-dev/vmctl/devices/mlx5/ib/management"
	"github.com/nvidia-dev/vmctl/devices/mlx5/ib/transport"
)

func (m *Engine) pollInfiniBandQueues() error {
	budget := 128
	for id, q := range m.ib.qps {
		current, err := m.ib.engine.QP(id)
		if err != nil {
			return err
		}
		q.config.State = current.State
		if current.State == transport.Reset {
			continue
		}
		var db [8]byte
		if err := m.memory.Read(ibGet(q.context[:], "doorbell"), db[:]); err != nil {
			return dmaFailure("read InfiniBand queue doorbells", err)
		}
		rp := binary.BigEndian.Uint32(db[:4]) & 0xffff
		sp := binary.BigEndian.Uint32(db[4:]) & 0xffff
		if !q.noRQ && (rp-q.receiveConsumer)&0xffff > 1<<q.rq.logSize || !q.noSQ && (sp-q.sendConsumer)&0xffff > 1<<q.sq.logSize {
			if err := m.failInfiniBandQP(q, ibFailure("InfiniBand queue producer exceeds ring capacity", fmt.Errorf("QP %d", id))); err != nil {
				return err
			}
			continue
		}
		for budget > 0 && !q.noRQ && q.receiveConsumer&0xffff != rp {
			accepted, err := m.postInfiniBandReceive(q)
			if err != nil {
				return err
			}
			if !accepted {
				break
			}
			budget--
		}
		if !q.sendActive || q.noSQ || q.config.State != transport.RTS && q.config.State != transport.Error {
			continue
		}
		if id > 1 && q.config.State != transport.Error && m.ib.port.Snapshot().State != management.StateActive {
			continue
		}
		for budget > 0 && q.sendConsumer&0xffff != sp {
			accepted, err := m.postInfiniBandSend(q, sp)
			if err != nil {
				return err
			}
			if !accepted {
				break
			}
			budget--
		}
		if q.sendConsumer&0xffff == sp {
			q.sendActive = false
		}
	}
	if budget == 0 && m.notifier != nil {
		m.notifier.Notify()
	}
	return nil
}

func decodeInfiniBandSGEs(data []byte, receive bool) ([]transport.SGE, error) {
	if len(data)%16 != 0 {
		return nil, ibFailure("InfiniBand scatter list is not descriptor-aligned", nil)
	}
	var sges []transport.SGE
	limit := 31
	if receive {
		limit = 8
	}
	for len(data) > 0 {
		size := binary.BigEndian.Uint32(data[:4])
		key := binary.BigEndian.Uint32(data[4:8])
		if receive && key == 0x100 {
			break
		}
		if size&0x80000000 != 0 {
			return nil, ibFailure("unsupported InfiniBand scatter descriptor flags", nil)
		}
		if size != 0 {
			sges = append(sges, transport.SGE{Address: binary.BigEndian.Uint64(data[8:16]), Length: size, Key: key})
			if len(sges) > limit {
				return nil, ibFailure("InfiniBand scatter list exceeds its descriptor limit", fmt.Errorf("maximum %d actual %d", limit, len(sges)))
			}
		}
		data = data[16:]
	}
	return sges, nil
}

func (m *Engine) postInfiniBandReceive(q *infiniBandQP) (bool, error) {
	id := q.config.QPN
	work := uint64(q.receiveConsumer)
	if q.config.State == transport.Error {
		done, err := m.queueInfiniBandWorkFailure(q, transport.Completion{QPN: id, WorkID: work, Receive: true, Status: transport.Flushed})
		if done {
			q.receiveConsumer++
		}
		return done, err
	}
	data := make([]byte, 1<<q.rq.logStride)
	if err := m.ringTransfer(q.rq, uint64(q.receiveConsumer)<<q.rq.logStride, data, false); err != nil {
		return false, err
	}
	sges, err := decodeInfiniBandSGEs(data, true)
	if err == nil {
		err = m.ib.engine.PostReceive(id, transport.ReceiveRequest{WorkID: work, SGEs: sges, ReserveGRH: q.config.Type == transport.UD})
	}
	if errors.Is(err, transport.ErrCapacity) {
		return false, nil
	}
	if err != nil {
		done, completionErr := m.queueInfiniBandWorkFailure(q, transport.Completion{QPN: id, WorkID: work, Receive: true, Status: transport.LocalProtectionError, Err: err})
		if !done {
			return false, completionErr
		}
		q.receiveConsumer++
		return true, completionErr
	}
	q.receiveConsumer++
	return true, nil
}

func (m *Engine) postInfiniBandSend(q *infiniBandQP, producer uint32) (bool, error) {
	var ctrl [16]byte
	if err := m.ringTransfer(q.sq, uint64(q.sendConsumer)*64, ctrl[:], false); err != nil {
		return false, err
	}
	ds := uint32(ctrl[7] & 63)
	blocks := (ds + 3) / 4
	opcode := ctrl[3]
	work := uint64(q.sendConsumer) | uint64(opcode)<<32
	if q.config.State == transport.Error {
		// Even malformed descriptors after a fault must produce flushes, not
		// cause a second local-operation error or skip the rest of the ring.
		blocks = min(max(blocks, 1), (producer-q.sendConsumer)&0xffff)
		done, err := m.queueInfiniBandWorkFailure(q, transport.Completion{QPN: q.config.QPN, WorkID: work, Status: transport.Flushed})
		if done {
			q.sendConsumer += blocks
		}
		return done, err
	}
	if ds == 0 || ds > 32 || blocks > (producer-q.sendConsumer)&0xffff || binary.BigEndian.Uint32(ctrl[4:8])>>8 != q.config.QPN || uint32(binary.BigEndian.Uint16(ctrl[1:3])) != q.sendConsumer&0xffff {
		err := ibFailure("invalid InfiniBand send WQE", fmt.Errorf("QP %d counter %d opcode %#x segments %d", q.config.QPN, q.sendConsumer, opcode, ds))
		done, completionErr := m.queueInfiniBandWorkFailure(q, transport.Completion{QPN: q.config.QPN, WorkID: work, Status: transport.LocalQPError, Err: err})
		if !done {
			return false, completionErr
		}
		q.sendConsumer += min(max(blocks, 1), (producer-q.sendConsumer)&0xffff)
		return true, completionErr
	}
	wqe := make([]byte, ds*16)
	if err := m.ringTransfer(q.sq, uint64(q.sendConsumer)*64, wqe, false); err != nil {
		return false, err
	}
	request, err := decodeInfiniBandSend(q, wqe, work)
	if err == nil {
		err = m.bindInfiniBandSend(q, &request)
	}
	if err == nil {
		err = m.ib.engine.PostSend(q.config.QPN, request)
	}
	if errors.Is(err, transport.ErrCapacity) {
		return false, nil
	}
	if err != nil {
		status := transport.LocalQPError
		if errors.Is(err, transport.ErrLocalProtection) {
			status = transport.LocalProtectionError
		}
		done, completionErr := m.queueInfiniBandWorkFailure(q, transport.Completion{QPN: q.config.QPN, WorkID: work, Status: status, Err: err})
		if !done {
			return false, completionErr
		}
		q.sendConsumer += blocks
		return true, completionErr
	}
	q.sendConsumer += blocks
	return true, nil
}

func decodeInfiniBandSend(q *infiniBandQP, w []byte, work uint64) (transport.SendRequest, error) {
	if len(w) < 16 || len(w)%16 != 0 {
		return transport.SendRequest{}, ibFailure("InfiniBand send WQE is truncated", nil)
	}
	r := transport.SendRequest{WorkID: work, Signaled: w[11]&8 != 0, Solicited: w[11]&2 != 0}
	offset := 16
	switch w[3] {
	case 0x0a:
		r.Operation = transport.Send
	case 0x08:
		r.Operation = transport.Write
	case 0x10:
		r.Operation = transport.Read
	case 0x11:
		r.Operation = transport.CompareSwap
	case 0x12:
		r.Operation = transport.FetchAdd
	default:
		return r, ibFailure("unsupported InfiniBand work request opcode", fmt.Errorf("opcode %#x", w[3]))
	}
	if q.config.Type == transport.UD {
		if r.Operation != transport.Send || len(w) < 64 {
			return r, ibFailure("invalid InfiniBand UD work request", nil)
		}
		av := w[16:64]
		global := binary.BigEndian.Uint32(av[28:32])
		r.Route = transport.GlobalRoute{Present: global&0x40000000 != 0, FlowLabel: global & 0xfffff,
			TrafficClass: av[26], HopLimit: av[27], ServiceLevel: av[12] & 15}
		r.SourceGIDIndex = uint16(global >> 20 & 0xff)
		copy(r.Route.DestinationGID[:], av[32:48])
		r.QKey = binary.BigEndian.Uint32(av[:4])
		r.DestinationQPN = binary.BigEndian.Uint32(av[8:12]) & 0xffffff
		r.DestinationLID = binary.BigEndian.Uint16(av[14:16])
		offset = 64
	} else if r.Operation != transport.Send {
		if len(w) < 32 {
			return r, ibFailure("InfiniBand remote work request lacks an address", nil)
		}
		r.RemoteAddress = binary.BigEndian.Uint64(w[16:24])
		r.RemoteKey = binary.BigEndian.Uint32(w[24:28])
		offset = 32
		if r.Operation == transport.CompareSwap || r.Operation == transport.FetchAdd {
			if q.config.Type != transport.RC || len(w) < 48 {
				return r, ibFailure("invalid InfiniBand atomic work request", nil)
			}
			r.SwapAdd = binary.BigEndian.Uint64(w[32:40])
			r.Compare = binary.BigEndian.Uint64(w[40:48])
			offset = 48
		}
	}
	if len(w) > offset && binary.BigEndian.Uint32(w[offset:offset+4])&0x80000000 != 0 {
		length := int(binary.BigEndian.Uint32(w[offset:offset+4]) & 0x7fffffff)
		if r.Operation == transport.Read || r.Operation == transport.CompareSwap || r.Operation == transport.FetchAdd || length > len(w)-offset-4 {
			return r, ibFailure("invalid InfiniBand inline work request", nil)
		}
		r.Inline = append([]byte{}, w[offset+4:offset+4+length]...)
		return r, nil
	}
	sges, err := decodeInfiniBandSGEs(w[offset:], false)
	r.SGEs = sges
	return r, err
}

func (m *Engine) failInfiniBandQP(q *infiniBandQP, cause error) error {
	if q.config.State == transport.Error {
		return nil
	}
	log.Printf("warning: %v", cause)
	return m.enterInfiniBandError(q)
}

func (m *Engine) enterInfiniBandError(q *infiniBandQP) error {
	if q.config.State == transport.Error {
		return nil
	}
	next := q.config
	next.State = transport.Error
	if err := m.ib.engine.ModifyQP(next); err != nil {
		return err
	}
	q.config = next
	ibSet(q.context[:], "state", 6)
	m.discardInfiniBandPending(q.config.QPN)
	return nil
}

// The engine owns completion ordering. Direct CQ publication here would let a
// newly rejected WQE overtake older in-flight work or a retained DMA retry.
func (m *Engine) queueInfiniBandWorkFailure(q *infiniBandQP, c transport.Completion) (bool, error) {
	var err error
	if c.Status == transport.Flushed {
		err = m.ib.engine.FlushWork(c)
	} else {
		err = m.ib.engine.RejectWork(c)
	}
	if err != nil {
		return false, err
	}
	q.config.State = transport.Error
	ibSet(q.context[:], "state", 6)
	m.discardInfiniBandPending(q.config.QPN)
	return true, m.drainInfiniBandCompletions()
}

func (m *Engine) discardInfiniBandPending(qpn uint32) {
	if p := m.ib.pending; len(p) >= ibSessionHeader && p[8] == ibSessionData && p[9]&1 == 0 && binary.BigEndian.Uint32(p[12:16]) == qpn {
		m.ib.pending = nil
	}
}

func (m *Engine) drainInfiniBandCompletions() error {
	// CQ ownership can be published before an EQ DMA failure. Retry only its
	// notification on the next frontend pass, never the already-visible CQE.
	for id, cq := range m.cqs {
		if err := m.notifyCQ(id, cq); err != nil {
			return err
		}
	}
	for budget := 0; budget < 128; budget++ {
		if m.ib.completion == nil {
			completion, ok := m.ib.engine.NextCompletion()
			if !ok {
				return nil
			}
			m.ib.completion = &completion
		}
		done, err := m.completeInfiniBand(*m.ib.completion)
		if done {
			m.ib.completion = nil
		}
		if err != nil {
			return err
		}
		if !done {
			return nil
		}
	}
	if m.notifier != nil {
		m.notifier.Notify()
	}
	return nil
}

// done marks either published CQ ownership or a completion retired after an
// asynchronous CQ fault. An EQ notification failure after publication still
// returns done, preventing a second CQE when the frontend retries.
func (m *Engine) completeInfiniBand(c transport.Completion) (done bool, err error) {
	q := m.ib.qps[c.QPN]
	if q == nil {
		return true, nil
	} // A destroyed QP no longer owns a guest completion queue.
	cq := uint32(ibGet(q.context[:], "send_cq"))
	if c.Receive {
		cq = uint32(ibGet(q.context[:], "recv_cq"))
	}
	if m.ib.faultedCQs[cq] {
		return true, m.faultInfiniBandCQ(cq)
	}
	if m.cqs[cq] == nil {
		return false, ibFailure("InfiniBand queue pair references a missing completion queue", fmt.Errorf("QP %d CQ %d", c.QPN, cq))
	}
	available, err := m.cqAvailable(cq)
	if err != nil {
		return false, err
	}
	if !available {
		err := m.faultInfiniBandCQ(cq)
		return m.ib.faultedCQs[cq], err
	}
	var event [64]byte
	opcode := byte(c.WorkID >> 32)
	binary.BigEndian.PutUint32(event[56:60], uint32(opcode)<<24|c.QPN)
	binary.BigEndian.PutUint16(event[60:62], uint16(c.WorkID&0xffff))
	if c.Receive {
		event[63] = 0x20 // MLX5_CQE_RESP_SEND, without immediate data.
		length := c.Length
		if q.config.Type == transport.UD {
			length += 40
		}
		binary.BigEndian.PutUint32(event[44:48], length)
		binary.BigEndian.PutUint16(event[22:24], c.SourceLID)
		flags := c.SourceQPN&0xffffff | uint32(c.ServiceLevel&15)<<24
		if c.GRH {
			flags |= 1 << 28
		}
		binary.BigEndian.PutUint32(event[24:28], flags)
	}
	if c.Status != transport.Success {
		event[63] = 0xd0
		if c.Receive {
			event[63] = 0xe0
		}
		syndrome := byte(c.Status)
		switch c.Status {
		case transport.RemoteInvalidRequest:
			syndrome = 0x12
		case transport.RemoteAccessError:
			syndrome = 0x13
		case transport.RemoteOperationError:
			syndrome = 0x14
		case transport.RetryExceeded:
			syndrome = 0x15
		case transport.RNRRetryExceeded:
			syndrome = 0x16
		}
		event[55] = syndrome
	}
	before := m.cqs[cq].producer
	err = m.completePacket(cq, event)
	done = m.cqs[cq].producer != before
	if done && c.Err != nil && c.Status != transport.Flushed {
		log.Printf("warning: %v", c.Err)
	}
	return done, err
}

func (m *Engine) faultInfiniBandCQ(cq uint32) error {
	if !m.ib.faultedCQs[cq] {
		var data [32]byte
		// Linux mlx5_eqe_cq_err places the CQN at the start of the event
		// union; the ordinary completion-event CQN is at a different offset.
		binary.BigEndian.PutUint32(data[:4], cq)
		data[11] = 1 // MLX5_CQ_ERROR_SYNDROME_CQ_OVERRUN.
		if err := m.postEvent(4, data); err != nil {
			return err
		}
		m.ib.faultedCQs[cq] = true
		log.Printf("warning: %v", ibFailure("InfiniBand completion queue overrun", fmt.Errorf("CQ %d", cq)))
	}
	// Every QP sharing the failed CQ must stop. Keep failure ordering stable.
	ids := make([]uint32, 0, len(m.ib.qps))
	for id, q := range m.ib.qps {
		if ibGet(q.context[:], "send_cq") == uint64(cq) || ibGet(q.context[:], "recv_cq") == uint64(cq) {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		if err := m.enterInfiniBandError(m.ib.qps[id]); err != nil {
			return err
		}
	}
	return nil
}
