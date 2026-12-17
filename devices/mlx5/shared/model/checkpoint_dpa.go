// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"context"
	"fmt"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"time"
)

func (m *Model) validateCheckpointDPA(runtime *Model) error {
	if m.dpaProcesses == nil {
		if len(m.dpaProcessIDs)+len(m.dpaThreads)+len(m.dpaUARs)+len(m.dpaOutboxes)+len(m.dpaWindows)+len(m.pccConfigs)+len(m.dpaProcessEvents) != 0 {
			return fmt.Errorf("DPA resources lack their process manager")
		}
		return nil
	}
	if err := m.dpaProcesses.CheckpointReady(); err != nil {
		return err
	}
	handles := map[dpa.Handle]bool{}
	ownerOf := func(id dpa.Handle, owner uint16) error {
		actual, err := m.dpaProcesses.CheckpointOwner(id)
		if err != nil {
			return fmt.Errorf("DPA process %d owner lookup: %w", id, err)
		}
		if actual != owner || !m.userContexts[owner] || !handles[id] {
			return fmt.Errorf("invalid DPA resource process ownership")
		}
		return nil
	}
	for wire, id := range m.dpaProcessIDs {
		owner, err := m.dpaProcesses.CheckpointOwner(id)
		if err != nil {
			return fmt.Errorf("DPA wire process %d lookup: %w", wire, err)
		}
		if wire == 0 || wire > m.nextDPAProcessID || !m.userContexts[owner] || handles[id] {
			return fmt.Errorf("invalid DPA process wire identity %d", wire)
		}
		handles[id] = true
	}
	if len(handles) != m.dpaProcesses.CheckpointCount() {
		return fmt.Errorf("DPA process mapping is incomplete")
	}
	seenThreads := map[*dpa.Thread]bool{}
	for id, r := range m.dpaThreads {
		if id == 0 || id > m.nextDPAThreadID || seenThreads[r.state] {
			return fmt.Errorf("invalid DPA thread identity %d", id)
		}
		seenThreads[r.state] = true
		if err := ownerOf(r.process, r.owner); err != nil {
			return err
		}
		if err := m.dpaProcesses.CheckpointThread(r.owner, r.process, r.state); err != nil {
			return fmt.Errorf("DPA thread %d: %w", id, err)
		}
	}
	for id, r := range m.dpaUARs {
		if id == 0 || id > m.nextDPAUARID {
			return fmt.Errorf("invalid DPA UAR identity")
		}
		if err := ownerOf(r.process, r.owner); err != nil {
			return err
		}
	}
	for id, r := range m.dpaOutboxes {
		if id == 0 || id > m.nextDPAOutboxID {
			return fmt.Errorf("invalid DPA outbox identity")
		}
		if err := ownerOf(r.process, r.owner); err != nil {
			return err
		}
		u, ok := m.dpaUARs[r.uar]
		if !ok || u.owner != r.owner || u.process != r.process {
			return fmt.Errorf("invalid DPA outbox UAR")
		}
		if b := r.pcc; b != nil {
			if b.owner != r.owner || b.process != r.process || b.processes != m.dpaProcesses || b.closed || b.events == nil || b.probes == nil || b.probeWire == nil || b.tags == nil || len(b.flows) > 256 || len(b.flows) != len(b.pacers) || len(b.flows) != len(b.flowTags) {
				return fmt.Errorf("invalid PCC outbox binding")
			}
			if err := b.events.CheckpointReady(b.owner, b.process); err != nil {
				return err
			}
			if err := b.probes.CheckpointReady(b.owner, b.process); err != nil {
				return err
			}
			if err := b.tags.CheckpointReady(); err != nil {
				return err
			}
			if err := b.probeWire.CheckpointReady(b.probes); err != nil {
				return err
			}
			for qpn, q := range b.flows {
				if q == nil || q != m.rdmaQPs[qpn] || q.pacer != b.pacers[qpn] || q.pacer == nil || q.pccTX == nil || q.pccTX.binding != b || q.pccTX.flowTag != b.flowTags[qpn] {
					return fmt.Errorf("invalid PCC flow alias %d", qpn)
				}
			}
		}
	}
	for id, r := range m.dpaWindows {
		if id == 0 || id > m.nextDPAWindowID || !m.resources[resourceKey{0x800, r.pd}] || m.resourceOwners[resourceKey{0x800, r.pd}] != r.owner {
			return fmt.Errorf("invalid DPA window identity")
		}
		if err := ownerOf(r.process, r.owner); err != nil {
			return err
		}
	}
	for id, r := range m.pccConfigs {
		if id == 0 || id > m.nextPCCConfigID || r == nil || r.owner != r.request.Owner || !m.userContexts[r.owner] {
			return fmt.Errorf("invalid PCC configuration")
		}
		graph, err := m.resolvePCCResources(r.request)
		if err != nil {
			return fmt.Errorf("PCC configuration resources: %w", err)
		}
		if graph.process != r.resources.process || graph.host != r.resources.host || graph.device != r.resources.device || len(graph.workers) != len(r.resources.workers) || len(graph.queues) != len(r.resources.queues) || len(graph.workerOrder) != len(r.resources.workerOrder) {
			return fmt.Errorf("invalid PCC configuration graph")
		}
		for id, cq := range graph.workers {
			if r.resources.workers[id] != cq {
				return fmt.Errorf("invalid PCC worker alias")
			}
		}
		for id, cq := range graph.queues {
			if r.resources.queues[id] != cq {
				return fmt.Errorf("invalid PCC queue alias")
			}
		}
		for i, id := range graph.workerOrder {
			if r.resources.workerOrder[i] != id {
				return fmt.Errorf("invalid PCC worker order")
			}
		}
		if r.binding != nil && m.dpaOutboxes[r.outbox].pcc != r.binding {
			return fmt.Errorf("invalid PCC configuration binding")
		}
	}
	for id, q := range m.rdmaQPs {
		if q == nil {
			return fmt.Errorf("nil RDMA queue %d", id)
		}
		if b := q.localOutbox; b != nil && b.model != runtime {
			return fmt.Errorf("local outbox has a stale model capability")
		}
	}
	return m.dpaProcesses.ValidateCheckpointCapabilities(func(owner uint16, id dpa.Handle, cap dpa.Outbox) error {
		b, ok := cap.(*dpaSendOutbox)
		if !ok || b.model != runtime || b.owner != owner || b.process != id {
			return fmt.Errorf("invalid DPA outbox capability")
		}
		r, ok := m.dpaOutboxes[b.configuration]
		if !ok || r.owner != owner || r.process != id || r.uar != b.uar {
			return fmt.Errorf("stale DPA outbox capability")
		}
		return nil
	}, func(owner uint16, id dpa.Handle, cap dpa.HostWindow) error {
		w, ok := cap.(*dpaHostWindow)
		if !ok || w.model != runtime || w.owner != owner || !m.resources[resourceKey{0x800, w.pd}] || m.resourceOwners[resourceKey{0x800, w.pd}] != owner {
			return fmt.Errorf("invalid DPA host-window capability")
		}
		return nil
	})
}

// Construct fresh callbacks on the detached graph. No DMA, execution, queue
// submission or guest-visible notification occurs before the atomic commit.
func (m *Model) bindCheckpointDPA(runtime *Model) error {
	if err := m.validateCheckpointDPA(runtime); err != nil {
		return err
	}
	if m.dpaProcesses != nil {
		if err := m.dpaProcesses.BindCheckpointRuntime(func() uint64 { return uint64(time.Since(runtime.started).Microseconds()) }, func(owner uint16, id dpa.Handle) (func(dpa.PCCProbePriority) error, error) {
			var selected *pccRateBinding
			for _, r := range m.dpaOutboxes {
				if b := r.pcc; b != nil && b.owner == owner && b.process == id && b.priorityEnabled {
					if selected != nil && selected != b {
						return nil, fmt.Errorf("ambiguous PCC priority binding")
					}
					selected = b
				}
			}
			if selected == nil {
				return nil, fmt.Errorf("missing PCC priority binding")
			}
			return func(update dpa.PCCProbePriority) error { return selected.applyProbePriority(runtime, update) }, nil
		}); err != nil {
			return err
		}
	}
	for id, q := range m.rdmaQPs {
		if q.localCopy != nil {
			q.localCopy.BindCheckpointRuntime(runtime.newHostCopyQueue(id, q, q.localCopy.Ring))
		}
		if q.localSend != nil {
			if q.dpaDUMEM != 0 {
				q.localSend.BindCheckpointRuntime(runtime.newDeviceSendQueue(q.dpaOwner, id, q, q.localPeer))
			} else {
				q.localSend.BindCheckpointRuntime(runtime.newHostSendQueue(q.dpaOwner, id, q, q.localPeer))
			}
		}
		if q.localReceive != nil {
			if q.dpaDUMEM != 0 {
				q.localReceive.BindCheckpointRuntime(runtime.newDeviceReceiveQueue(q.dpaOwner, id, q))
			} else {
				q.localReceive.BindCheckpointRuntime(runtime.newHostReceiveQueue(q.dpaOwner, id, q))
			}
		}
	}
	return nil
}

func (m *Model) validateCheckpointLocalQP(id uint32, q *rdmaQP) error {
	if err := q.localSend.CheckpointReady(); err != nil {
		return err
	}
	if err := q.localReceive.CheckpointReady(); err != nil {
		return err
	}
	if err := q.localCopy.CheckpointReady(); err != nil {
		return err
	}
	if q.localRQ != nil {
		if err := checkpointRDMARing(*q.localRQ); err != nil {
			return err
		}
	}
	if q.dpaOwner == 0 {
		if q.control != nil || q.localRQ != nil || q.localOutbox != nil || q.localCopy != nil || q.localSend != nil || q.localReceive != nil || q.hostEndpoint || q.hostRingUMEM != 0 || q.hostDoorbellUMEM != 0 || q.dpaDUMEM != 0 || q.dpaUAR != 0 || q.dpaSendCQ != 0 || q.dpaReceiveCQ != 0 || q.dpaDoorbell != 0 || q.localPeer != 0 {
			return fmt.Errorf("local queue %d lacks DPA ownership", id)
		}
		return nil
	}
	if !m.userContexts[q.dpaOwner] || m.dpaProcesses == nil {
		return fmt.Errorf("local queue %d has invalid DPA owner", id)
	}
	if q.localSend != nil && (q.localSend.QPN != id || q.localSend.PD != uint32(qpGet(q.context[:], 0x28, 24))) {
		return fmt.Errorf("invalid local SEND identity")
	}
	if q.localReceive != nil && q.localRQ == nil && q.dpaDUMEM != 0 {
		return fmt.Errorf("DPA receive queue lacks ring")
	}
	if q.localOutbox != nil {
		b := q.localOutbox
		if b.model == nil {
			return fmt.Errorf("missing local outbox model")
		}
		r, ok := m.dpaOutboxes[b.configuration]
		if !ok || r.owner != q.dpaOwner || r.process != b.process || b.uar != q.dpaUAR || !b.pending {
			return fmt.Errorf("invalid local outbox alias")
		}
	}
	return nil
}

func (m *Model) freezeDPA(ctx context.Context) error {
	if m.checkpointDPA != nil {
		return nil
	}
	lease, err := m.dpaProcesses.Freeze(ctx)
	if err != nil {
		return err
	}
	m.checkpointDPA = lease
	for i := range m.sfs {
		if child := m.sfs[i].model; child != nil {
			if err := child.freezeDPA(ctx); err != nil {
				m.resumeDPA()
				return err
			}
		}
	}
	return nil
}
func (m *Model) resumeDPA() {
	m.checkpointDPA.Resume()
	m.checkpointDPA = nil
	for i := range m.sfs {
		if child := m.sfs[i].model; child != nil {
			child.resumeDPA()
		}
	}
}
