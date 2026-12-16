// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import "github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"

// pccResources captures identities, not merely reusable wire IDs. Resource
// admission must pin these dependencies before publishing a PCC_CONFIG.
// Resolving the graph does not imply the worker has initialized or is ACTIVE.
type pccResources struct {
	workerOrder  []uint32
	process      dpa.Handle
	host, device *rdmaQP
	workers      map[uint32]*completionQueue
	queues       map[uint32]*completionQueue
}

func (m *Model) resolvePCCResources(request dpa.PCCCreate) (pccResources, error) {
	return m.resolvePCCResourcesWithInspection(request, false)
}

// Checkpoint validation can run while the DPA execution gate is frozen. Only
// that path may use the inspection accessor; live admission retains its gate.
func (m *Model) resolvePCCResourcesWithInspection(request dpa.PCCCreate, checkpoint bool) (pccResources, error) {
	fail := func() (pccResources, error) { return pccResources{}, dpa.ErrPermission }
	if request.Owner == 0 || !m.userContexts[request.Owner] || len(request.CQs) == 0 || len(request.CQs) > 128 || m.dpaProcesses == nil {
		return fail()
	}
	host := m.rdmaQPs[request.CommandQP]
	if host == nil || host.retired || host.dpaOwner != request.Owner || host.hostRingUMEM == 0 || !host.hostEndpoint && host.localRQ == nil || host.state != 3 {
		return fail()
	}
	device := m.rdmaQPs[host.localPeer]
	if device == nil || device.retired || device.dpaOwner != request.Owner || device.dpaDUMEM == 0 || device.localRQ == nil || device.state != 3 || device.localPeer != request.CommandQP {
		return fail()
	}
	uar, ok := m.dpaUARs[device.dpaUAR]
	if !ok || uar.owner != request.Owner {
		return fail()
	}
	lookup := m.dpaProcesses.DUMEM
	if checkpoint {
		lookup = m.dpaProcesses.CheckpointDUMEM
	}
	mid, _, _, err := lookup(request.Owner, uar.process)
	if err != nil || mid != device.dpaDUMEM {
		return fail()
	}
	// Both heap accessors already reject exited processes. Keep the ordinary
	// admission status check outside the checkpoint path: Status enters gate.
	if !checkpoint {
		if _, exited, err := m.dpaProcesses.Status(request.Owner, uar.process); err != nil || exited {
			return fail()
		}
	}
	queues := make(map[uint32]*completionQueue)
	for _, q := range []*rdmaQP{host, device} {
		if q.hostEndpoint {
			if q != host || q.dpaSendCQ != 0 || q.dpaReceiveCQ != 0 || q.localRQ != nil || q.context[172] != 3 || q.context[10]&0x80 == 0 {
				return fail()
			}
			continue
		}
		for _, id := range []uint32{q.dpaSendCQ, q.dpaReceiveCQ} {
			cq := m.cqs[id]
			if cq == nil || cq.owner != request.Owner || cq.dumem != q.dpaDUMEM {
				return fail()
			}
			queues[id] = cq
		}
	}
	resources := pccResources{queues: queues, process: uar.process, host: host, device: device, workers: make(map[uint32]*completionQueue)}
	for _, id := range request.CQs {
		cq := m.cqs[id]
		if cq == nil || cq.owner != request.Owner || cq.dumem != mid || cq.dpaThread == 0 || cq.ring.LogStride != 6 {
			return fail()
		}
		thread, ok := m.dpaThreads[cq.dpaThread]
		if !ok || thread.owner != request.Owner || thread.process != uar.process {
			return fail()
		}
		workerUAR, ok := m.dpaUARs[cq.dpaUAR]
		if !ok || workerUAR.owner != request.Owner || workerUAR.process != uar.process {
			return fail()
		}
		// The public host repeats worker CQs to fill its indirection table.
		// Preserve slot weighting while pinning each queue identity once.
		resources.workerOrder = append(resources.workerOrder, id)
		resources.workers[id] = cq
		resources.queues[id] = cq
	}
	return resources, nil
}

// attachResources is an adapter admission step, not a readiness transition.
func (r *pccRateBinding) attachResources(m *Model, request dpa.PCCCreate) error {
	if r == nil || r.closed {
		return dpa.ErrClosed
	}
	if r.dependencies != nil {
		return dpa.ErrBusy
	}
	if request.Owner != r.owner {
		return dpa.ErrPermission
	}
	resources, err := m.resolvePCCResources(request)
	if err != nil {
		return err
	}
	if resources.process != r.process {
		return dpa.ErrPermission
	}
	r.dependencies = &resources
	return nil
}
func (m *Model) pccQPInUse(q *rdmaQP) bool {
	for _, config := range m.pccConfigs {
		if config.resources.host == q || config.resources.device == q {
			return true
		}
	}
	for _, outbox := range m.dpaOutboxes {
		r := outbox.pcc
		if r != nil && !r.closed && r.dependencies != nil && (r.dependencies.host == q || r.dependencies.device == q) {
			return true
		}
	}
	return false
}
