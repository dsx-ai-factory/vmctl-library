// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"errors"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dma"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/queue"
)

// dpaSendOutbox only enqueues while Run holds the process lock. It retains no
// interpreter memory; actual WQE/key/DMA processing happens on the event loop.
type dpaSendOutbox struct {
	model              *Model
	owner              uint16
	process            dpa.Handle
	configuration, uar uint32
	pending            bool
}

func (b *dpaSendOutbox) live() bool {
	r, ok := b.model.dpaOutboxes[b.configuration]
	return ok && r.owner == b.owner && r.process == b.process && r.uar == b.uar
}
func (b *dpaSendOutbox) Busy() (bool, error) {
	if !b.live() {
		return false, dpa.ErrPermission
	}
	return b.pending, nil
}
func (b *dpaSendOutbox) SubmitSend(_ dma.Memory, id uint32, producer uint16) error {
	if !b.live() {
		return dpa.ErrPermission
	}
	qp := b.model.rdmaQPs[id]
	if qp == nil || qp.dpaOwner != b.owner || qp.dpaDUMEM == 0 || qp.dpaUAR != b.uar || qp.state != 3 {
		return dpa.ErrPermission
	}
	if b.pending || qp.localOutbox != nil {
		return dpa.ErrBusy
	}
	consumer := uint32(0)
	if qp.localSend != nil {
		consumer = qp.localSend.Consumer()
	}
	if (uint32(producer)-consumer)&65535 > uint32(1)<<qp.ring.LogSize {
		return queue.ErrSend
	}
	b.pending = true
	qp.localOutbox = b
	qp.localProducer = producer
	b.model.schedule(packetWork{model: b.model, id: id, kind: workDPASend})
	return nil
}
func (m *Model) finishDPASend(qp *rdmaQP) {
	if qp.localOutbox != nil {
		qp.localOutbox.pending = false
		qp.localOutbox = nil
	}
}
func (m *Model) cancelDPASend(id uint32, qp *rdmaQP) {
	owner := m.dispatchOwner()
	work := packetWork{model: m, id: id, kind: workDPASend}
	delete(owner.blocked, work)
	// Queued stale IDs are harmless: QPNs are monotonic and execution looks up
	// the live object. Release the busy flag immediately on destruction.
	m.finishDPASend(qp)
}
func (m *Model) runDPASend(id uint32) (bool, error) {
	qp := m.rdmaQPs[id]
	if qp == nil || qp.localOutbox == nil {
		return false, nil
	}
	b := qp.localOutbox
	peer := m.rdmaQPs[qp.localPeer]
	if !b.live() || peer == nil || peer.dpaOwner != b.owner || peer.localPeer != id {
		m.finishDPASend(qp)
		qp.state = 6
		return false, dpa.ErrPermission
	}
	err := m.submitLocalSend(b.owner, id, qp.localProducer)
	if errors.Is(err, queue.ErrReceive) {
		owner := m.dispatchOwner()
		if owner.blocked == nil {
			owner.blocked = make(map[packetWork]waitReason)
		}
		owner.blocked[packetWork{model: m, id: id, kind: workDPASend}] = waitCompletion
		return false, nil
	}
	m.finishDPASend(qp)
	if err != nil {
		qp.state = 6
	}
	return false, err
}

// ArmCQ queues notification work; no process-memory callback occurs under Run.
func (b *dpaSendOutbox) ArmCQ(id, consumer uint32) error {
	if !b.live() {
		return dpa.ErrPermission
	}
	cq := b.model.cqs[id]
	if cq == nil || cq.owner != b.owner || cq.dumem == 0 || cq.dpaUAR != b.uar {
		return dpa.ErrPermission
	}
	if b.pending || cq.armOutbox != nil {
		return dpa.ErrBusy
	}
	if consumer > 0xffffff || !cq.ignoreOverrun() && cq.pending(consumer) > uint32(1)<<cq.ring.LogSize {
		return dpa.ErrRange
	}
	b.pending = true
	cq.armOutbox = b
	cq.pendingArmConsumer = consumer
	b.model.schedule(packetWork{model: b.model, id: id, cq: cq, kind: workDPACQArm})
	return nil
}
func (m *Model) runDPACQArm(id uint32, cq *completionQueue) error {
	if cq == nil || m.cqs[id] != cq || cq.armOutbox == nil {
		return nil
	}
	b := cq.armOutbox
	defer func() { b.pending = false; cq.armOutbox = nil }()
	if !b.live() {
		return dpa.ErrPermission
	}
	cq.armConsumer = cq.pendingArmConsumer
	cq.armed = true
	m.resumeCompletion(id)
	if err := m.notifyCQ(id, cq); err != nil {
		cq.pendingNotification = true
		m.tracePacketDrop(err)
	}
	return nil
}
