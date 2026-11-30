// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"errors"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"sort"
)

// installPCCBinding establishes dependencies and storage, not ACTIVE status.
// Guest PCC_CONFIG admission must separately validate its probe-slot semantics
// and enable supported packet routes before reporting readiness.
func (m *Model) installPCCBinding(request dpa.PCCCreate) (uint32, *pccRateBinding, error) {
	resources, err := m.resolvePCCResources(request)
	if err != nil {
		return 0, nil, err
	}
	// Preflight all current network flows before allocating table storage.
	var flows []uint32
	for _, outbox := range m.dpaOutboxes {
		if outbox.pcc != nil && !outbox.pcc.closed && outbox.pcc.dependencies != nil {
			return 0, nil, dpa.ErrBusy
		}
	}
	for id, q := range m.rdmaQPs {
		if q.dpaOwner != 0 || q.retired || q.state != 3 {
			continue
		}
		if id == 0 || id > 0xffffff || q.pacer != nil || q.pccTX != nil {
			return 0, nil, dpa.ErrPermission
		}
		flows = append(flows, id)
	}
	if len(flows) > 256 || m.plane > 31 {
		return 0, nil, dpa.ErrLimit
	}
	sort.Slice(flows, func(i, j int) bool { return flows[i] < flows[j] })
	var selected uint32
	for id, outbox := range m.dpaOutboxes {
		if !outbox.pccEnabled || outbox.owner != request.Owner || outbox.process != resources.process {
			continue
		}
		matches := true
		for _, cq := range resources.workers {
			if cq.dpaUAR != outbox.uar {
				matches = false
				break
			}
		}
		if !matches {
			continue
		}
		if selected != 0 || outbox.pcc != nil {
			return 0, nil, dpa.ErrBusy
		}
		selected = id
	}
	if selected == 0 {
		return 0, nil, dpa.ErrPermission
	}
	binding, err := newPCCRateBinding(request.Owner, resources.process, 65536)
	if err != nil {
		return 0, nil, err
	}
	// Provision atomically before publication. Failure cannot pin resources or
	// replace an existing outbox binding; the shared API rolls back partial maps.
	caps := m.maximumCaps()
	application := uint16(get(caps[:], "cmd_hca_cap", "vhca_id"))
	if err := m.dpaProcesses.ProvisionPCCTableForApplication(request.Owner, resources.process, application, 256); err != nil {
		binding.close()
		return 0, nil, err
	}
	binding.processes = m.dpaProcesses
	if request.ProbeConfiguration&(1<<52) != 0 {
		if err := m.dpaProcesses.ProvisionPCCPriorityQueues(request.Owner, resources.process, len(resources.workers), func(update dpa.PCCProbePriority) error { return binding.applyProbePriority(m, update) }); err != nil {
			binding.close()
			return 0, nil, errors.Join(err, m.dpaProcesses.ReleasePCCTable(request.Owner, resources.process))
		}
		binding.priorityEnabled = true
	}
	binding.dependencies = &resources
	binding.tableProvisioned = true
	outbox := m.dpaOutboxes[selected]
	outbox.pcc = binding
	m.dpaOutboxes[selected] = outbox
	for _, qpn := range flows {
		if err := binding.bindNetworkFlow(m, selected, qpn); err != nil {
			// Event-loop serialization means no event was published during
			// admission. Roll back routes and reclaim the unused table.
			binding.close()
			outbox.pcc = nil
			m.dpaOutboxes[selected] = outbox
			return 0, nil, errors.Join(err, m.dpaProcesses.ReleasePCCTable(request.Owner, resources.process))
		}
	}
	return selected, binding, nil
}
