// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/pcc"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/rc"
	"time"
)

// pccRateBinding belongs to one validated outbox. PCC_CONFIG activation must
// establish the command channel and worker queues before installing it. It is
// not created by an ordinary outbox or by capability queries.
type pccRateBinding struct {
	dependencies     *pccResources
	tableProvisioned bool
	priorityEnabled  bool
	processes        *dpa.Processes
	priorities       map[uint32]byte
	closed           bool
	owner            uint16
	process          dpa.Handle
	events           *dpa.PCCEvents
	probes           *dpa.PCCProbes
	probeWire        *pcc.Transport
	tags             *dpa.PCCFlowTags
	flowTags         map[uint32]uint32
	flows            map[uint32]*rdmaQP
	pacers           map[uint32]*rc.Pacer
}

func newPCCRateBinding(owner uint16, process dpa.Handle, capacity int) (*pccRateBinding, error) {
	events, err := dpa.NewPCCEvents(owner, process, capacity)
	if err != nil {
		return nil, err
	}
	tags, err := dpa.NewPCCFlowTags(256)
	if err != nil {
		return nil, err
	}
	// Bound unanswered requests independently of the worker event-token pool.
	// One second is the emulator's expiry policy, not a hardware timeout claim.
	probes, err := dpa.NewPCCProbes(owner, process, 256, time.Second)
	if err != nil {
		return nil, err
	}
	return &pccRateBinding{priorities: make(map[uint32]byte), probeWire: pcc.NewTransport(probes), probes: probes, tags: tags, flowTags: make(map[uint32]uint32), owner: owner, process: process, events: events, flows: make(map[uint32]*rdmaQP), pacers: make(map[uint32]*rc.Pacer)}, nil
}

// bindFlow captures the live QP identity, not just a reusable numeric handle.
// The caller must first authorize this flow for its PCC_CONFIG and serialize
// resource changes on the device event loop.
func (r *pccRateBinding) bindFlow(m *Model, id uint32, lineBPS uint64) error {
	q := m.rdmaQPs[id]
	if r == nil || r.closed || id == 0 || id > 0xffffff || q == nil || q.retired || q.state != 3 || q.dpaOwner != 0 || q.pacer != nil {
		return dpa.ErrPermission
	}
	if len(r.flows) >= 256 {
		return dpa.ErrLimit
	}
	p, err := rc.NewPacer(lineBPS)
	if err != nil {
		return err
	}
	tag, err := r.tags.Allocate()
	if err != nil {
		return err
	}
	r.flowTags[id] = tag
	r.flows[id], r.pacers[id], q.pacer = q, p, p
	return nil
}

func (r *pccRateBinding) close() {
	if r == nil {
		return
	}
	r.closed = true
	r.dependencies = nil
	r.events.Close()
	r.probeWire.Close()
	for id, q := range r.flows {
		if r.priorityEnabled {
			_ = r.processes.ClearPCCFlowHint(r.owner, r.process, r.flowTags[id])
		}
		if q.pacer == r.pacers[id] {
			q.pacer = nil
			q.pccTX = nil
		}
	}
	clear(r.priorities)
	clear(r.flows)
	clear(r.pacers)
	clear(r.flowTags)
}

// ApplyCongestionUpdate changes only serialized transport state. Unlike SEND
// and CQ arming, it performs no DMA and never reenters the DPA process lock.
func (b *dpaSendOutbox) ApplyCongestionUpdate(update dpa.CongestionUpdate) error {
	if !b.live() {
		return dpa.ErrPermission
	}
	r := b.model.dpaOutboxes[b.configuration].pcc
	if r == nil {
		return dpa.ErrPermission
	}
	return r.events.Apply(b.owner, b.process, update, func(flow uint64, u dpa.CongestionUpdate) error {
		if flow > 0xffffff || u.ProbeSlot != 0 {
			return dpa.ErrPermission
		}
		id := uint32(flow)
		q := r.flows[id]
		p := r.pacers[id]
		if q == nil || p == nil || q != b.model.rdmaQPs[id] || q.retired || q.state != 3 || q.pacer != p {
			return dpa.ErrPermission
		}
		// PCCEvents.Apply already rejected zero rates. The live pacer has a
		// valid immutable line rate, so SetReciprocal cannot fail after queueing.
		if u.Probe {
			if err := r.queueProbe(b.model, id, time.Now()); err != nil && err != dpa.ErrBusy {
				return err
			}
			// One outstanding request per flow: repeated requests coalesce,
			// while their rate update and event-token retirement still apply.
		}
		return p.SetReciprocal(u.ReciprocalRate)
	})
}

func (m *Model) removePCCFlow(id uint32, q *rdmaQP) {
	for _, outbox := range m.dpaOutboxes {
		r := outbox.pcc
		if r == nil || r.flows[id] != q {
			continue
		}
		if r.priorityEnabled {
			_ = r.processes.ClearPCCFlowHint(r.owner, r.process, r.flowTags[id])
		}
		delete(r.priorities, id)
		r.events.RemoveFlow(uint64(id))
		r.probeWire.RemoveFlow(uint64(r.flowTags[id]))
		if q.pacer == r.pacers[id] {
			q.pacer = nil
			q.pccTX = nil
		}
		delete(r.flows, id)
		delete(r.pacers, id)
		// Keep this slot reserved: already-published worker CQEs may still name it.
		// PCC_CONFIG teardown/drain must establish quiescence before slot reuse.
		delete(r.flowTags, id)
	}
}

// publishEvent runs outside Processes.Run. It publishes the encoded event and
// token with CQ ownership last, then uses the normal owned-thread notification.
// CQ capacity and all resource identities are checked before reserving a token.
func (r *pccRateBinding) publishEvent(m *Model, configuration, cqn uint32, token uint16, event dpa.PCCEvent) error {
	if r == nil {
		return dpa.ErrClosed
	}
	return r.events.Publish(token, uint64(event.QPN), func() error { return r.publishEventEntry(m, configuration, cqn, token, event) })
}
func (r *pccRateBinding) publishEventEntry(m *Model, configuration, cqn uint32, token uint16, event dpa.PCCEvent) error {
	if r == nil || r.closed {
		return dpa.ErrClosed
	}
	outbox, ok := m.dpaOutboxes[configuration]
	if !ok || outbox.pcc != r || outbox.owner != r.owner || outbox.process != r.process {
		return dpa.ErrPermission
	}
	cq := m.cqs[cqn]
	if cq == nil || cq.owner != r.owner || cq.dumem == 0 || cq.dpaThread == 0 || cq.dpaUAR != outbox.uar || cq.ring.LogStride != 6 {
		return dpa.ErrPermission
	}
	if r.dependencies != nil && r.dependencies.workers[cqn] != cq {
		return dpa.ErrPermission
	}
	worker, ok := m.dpaThreads[cq.dpaThread]
	if !ok || worker.owner != r.owner || worker.process != r.process {
		return dpa.ErrPermission
	}
	if err := m.pccWorkerReady(r.owner, r.process, cq, false); err != nil {
		return err
	}
	q := r.flows[event.QPN]
	if q == nil || q != m.rdmaQPs[event.QPN] || q.retired || q.state != 3 || q.pacer != r.pacers[event.QPN] {
		return dpa.ErrPermission
	}
	payload, err := event.Encode()
	if err != nil {
		return err
	}
	available, err := m.cqAvailable(cqn)
	if err != nil {
		return err
	}
	if !available {
		return dpa.ErrBusy
	}
	var entry [64]byte
	copy(entry[:], payload[:])
	binary.BigEndian.PutUint16(entry[:], token)
	return m.completePacket(cqn, entry)
}
