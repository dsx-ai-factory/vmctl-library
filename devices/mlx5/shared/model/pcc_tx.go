// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"time"
)

// A bounded queue per flow retains events while a worker CQ is blocked. The
// packet has already been accepted by the link; its event is retried without
// retransmitting the packet. Subsequent packets wait for event publication.
type pccTXRoute struct {
	binding                                    *pccRateBinding
	configuration, cqn, qpn, flowTag, sequence uint32
	cq                                         *completionQueue
	vhca                                       uint16
	port, plane                                byte
	pending                                    *dpa.PCCEvent
	backlog                                    []dpa.PCCEvent
}

func (r *pccRateBinding) routeTX(m *Model, configuration, cqn, qpn uint32, vhca uint16, port, plane byte) error {
	if r == nil || r.closed {
		return dpa.ErrClosed
	}
	resource, ok := m.dpaOutboxes[configuration]
	cq := m.cqs[cqn]
	q := r.flows[qpn]
	if !ok || resource.pcc != r || resource.owner != r.owner || resource.process != r.process || cq == nil || cq.owner != r.owner || cq.dumem == 0 || cq.dpaUAR != resource.uar || cq.dpaThread == 0 || q == nil || q != m.rdmaQPs[qpn] || q.retired || q.state != 3 || q.pacer != r.pacers[qpn] || cq.ring.LogStride != 6 || q.pccTX != nil || port > 7 || plane > 31 {
		return dpa.ErrPermission
	}
	if r.dependencies != nil && r.dependencies.workers[cqn] != cq {
		return dpa.ErrPermission
	}
	worker, ok := m.dpaThreads[cq.dpaThread]
	if !ok || worker.owner != r.owner || worker.process != r.process {
		return dpa.ErrPermission
	}
	// Table storage stays owned by the process after binding teardown: queued
	// worker events can still reference it. Process destruction reclaims it.
	if !r.tableProvisioned {
		if err := m.dpaProcesses.ProvisionPCCTableForApplication(r.owner, r.process, vhca, 256); err != nil {
			return err
		}
		r.tableProvisioned = true
	}
	if r.priorityEnabled {
		dscp, _ := rdmaTrafficClass(q)
		if err := r.processes.SetPCCFlowHint(r.owner, r.process, r.flowTags[qpn], qpn, dscp); err != nil {
			return err
		}
	}
	q.pccTX = &pccTXRoute{binding: r, configuration: configuration, cqn: cqn, qpn: qpn, flowTag: r.flowTags[qpn], cq: cq, vhca: vhca, port: port, plane: plane}
	return nil
}

func (r *pccTXRoute) accepted(m *Model, now time.Time, frameBytes int, flags byte) {
	r.sequence++
	timestamp := uint32(now.Sub(m.started).Nanoseconds())
	// Public CX9 TX counters are per-event packet and 32-byte counts. This
	// software policy emits one event per accepted frame, counting frame bytes
	// rounded up to32. Event coalescing is not implied.
	event := dpa.PCCEvent{QPN: r.qpn, VHCA: r.vhca, FlowTag: r.flowTag, Sequence: r.sequence, Timestamp: timestamp, Type: 3, Flags: flags, Port: r.port, Plane: r.plane, Specific: [4]uint32{timestamp, 1<<16 | uint32((frameBytes+31)/32)&0xffff, 0, 0}}
	r.pending = &event
	_ = r.flush(m) // Retained on failure; the next pump retries before another send.
}

// Received notifications cannot backpressure the peer. Retain at most 64
// ordered events per flow and report overflow explicitly. TX waits until this
// queue drains; CNP never consumes the RC packet sequence or acknowledges data.
func (r *pccTXRoute) congestion(m *Model, now time.Time) error {
	if r.pending != nil && len(r.backlog) >= 63 {
		return dpa.ErrLimit
	}
	r.sequence++
	timestamp := uint32(now.Sub(m.started).Nanoseconds())
	event := dpa.PCCEvent{QPN: r.qpn, VHCA: r.vhca, FlowTag: r.flowTag, Sequence: r.sequence, Timestamp: timestamp, Type: 2, Port: r.port, Plane: r.plane, Specific: [4]uint32{timestamp, r.sequence, 1, 0}}
	if r.pending == nil {
		r.pending = &event
	} else {
		r.backlog = append(r.backlog, event)
	}
	err := r.flush(m)
	if err == dpa.ErrBusy || err == dpa.ErrLimit {
		return nil
	} // Retained, not lost.
	return err
}

func (r *pccTXRoute) flush(m *Model) error {
	for r.pending != nil {
		if m.cqs[r.cqn] != r.cq {
			return dpa.ErrPermission
		}
		event := *r.pending
		_, err := r.binding.events.PublishNext(uint64(r.qpn), func(token uint16) error { return r.binding.publishEventEntry(m, r.configuration, r.cqn, token, event) })
		if err != nil {
			return err
		}
		r.pending = nil
		if len(r.backlog) != 0 {
			next := r.backlog[0]
			r.backlog = r.backlog[1:]
			r.pending = &next
		}
	}
	r.backlog = nil
	return nil
}

// publishProbe delivers a measured legacy RTT response using the public PCC
// timestamp getters' full nanosecond words. Version zero has no packed port
// metadata. The tracker retains ownership until CQ publication succeeds.
// Flow is a generation tag, so a recycled QPN cannot receive an old result.
func (b *pccRateBinding) publishProbe(m *Model, result dpa.PCCProbeResult) error {
	if b == nil || b.closed {
		return dpa.ErrClosed
	}
	if result.Flow == 0 || result.Flow > 0xffffffff {
		return dpa.ErrPermission
	}
	for qpn, tag := range b.flowTags {
		if uint64(tag) != result.Flow {
			continue
		}
		q := b.flows[qpn]
		if q == nil || q != m.rdmaQPs[qpn] || q.pccTX == nil || q.pccTX.binding != b || q.pccTX.flowTag != tag {
			return dpa.ErrPermission
		}
		r := q.pccTX
		if m.cqs[r.cqn] != r.cq {
			return dpa.ErrPermission
		}
		if r.pending != nil {
			return dpa.ErrBusy
		}
		event := dpa.PCCEvent{QPN: qpn, VHCA: r.vhca, FlowTag: tag, Sequence: r.sequence + 1, Timestamp: result.Received, Type: 6, Port: r.port, Plane: r.plane, Specific: [4]uint32{result.Sent, result.RemoteReceived, result.RemoteSent, 0}}
		_, err := b.events.PublishNext(uint64(qpn), func(token uint16) error {
			return b.publishEventEntry(m, r.configuration, r.cqn, token, event)
		})
		if err == nil {
			r.sequence++
		}
		return err
	}
	return dpa.ErrPermission
}

// A routed worker queue is a live dependency even when it contains no events.
// Closing the PCC binding or removing the flow releases this dependency.
func (m *Model) pccCQInUse(id uint32, cq *completionQueue) bool {
	for _, config := range m.pccConfigs {
		if config.resources.queues[id] == cq {
			return true
		}
	}
	for _, outbox := range m.dpaOutboxes {
		r := outbox.pcc
		if r != nil && !r.closed && r.dependencies != nil && r.dependencies.queues[id] == cq {
			return true
		}
	}

	for _, q := range m.rdmaQPs {
		if route := q.pccTX; route != nil && route.cqn == id && route.cq == cq {
			return true
		}
	}
	return false
}
