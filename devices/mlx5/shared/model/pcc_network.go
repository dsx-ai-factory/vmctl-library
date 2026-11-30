// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import "github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"

// bindNetworkFlow uses stable QPN sharding over the guest's ordered worker
// list. This is a software scheduling policy, not a hardware hash claim.
func (r *pccRateBinding) bindNetworkFlow(m *Model, configuration, qpn uint32) error {
	if r == nil || r.dependencies == nil || len(r.dependencies.workerOrder) == 0 {
		return dpa.ErrPermission
	}
	workers := r.dependencies.workerOrder
	cqn := workers[int(qpn)%len(workers)]
	caps := m.maximumCaps()
	vhca := uint16(get(caps[:], "cmd_hca_cap", "vhca_id"))
	return r.bindRoutedFlow(m, configuration, cqn, qpn, vhca, 0, m.plane)
}

// New network QPs join the installed PCC binding when entering RTS. Local
// command-channel QPs are excluded. A function has at most one such binding.
func (m *Model) bindPCCNetworkFlow(qpn uint32) error {
	q := m.rdmaQPs[qpn]
	if q == nil || q.dpaOwner != 0 {
		return nil
	}
	var selected uint32
	var binding *pccRateBinding
	for id, outbox := range m.dpaOutboxes {
		if outbox.pcc == nil || outbox.pcc.closed || outbox.pcc.dependencies == nil {
			continue
		}
		if binding != nil {
			return dpa.ErrBusy
		}
		selected, binding = id, outbox.pcc
	}
	if binding == nil {
		return nil
	}
	return binding.bindNetworkFlow(m, selected, qpn)
}
