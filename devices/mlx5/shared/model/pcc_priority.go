// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import "github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"

// Called under the DPA interpreter lock. Only serialized model state may be
// touched here: no process API, DMA, or recursive runtime entry.
func (b *pccRateBinding) applyProbePriority(m *Model, update dpa.PCCProbePriority) error {
	if b.closed || !b.priorityEnabled || update.DSCP > 63 {
		return dpa.ErrPermission
	}
	q := b.flows[update.QPN]
	if q == nil || q != m.rdmaQPs[update.QPN] || q.retired || q.state != 3 || q.pccTX == nil || q.pccTX.binding != b || q.pacer != b.pacers[update.QPN] {
		return dpa.ErrPermission
	}
	if update.Enabled {
		b.priorities[update.QPN] = update.DSCP
	} else {
		delete(b.priorities, update.QPN)
	}
	return nil
}

// Public Linux mlx5_ifc_qpc_bits primary_address_path begins at bit 0xc0.
// Its ADS tclass is at 0x64; f_dscp/f_ecn select explicit fields at 0x10a/0x108.
func rdmaTrafficClass(q *rdmaQP) (dscp, ecn byte) {
	tc := byte(qpGet(q.context[:], 0x124, 8))
	dscp, ecn = tc>>2, tc&3
	if qpGet(q.context[:], 0x1c4, 1) != 0 {
		dscp = byte(qpGet(q.context[:], 0x1ca, 6))
	}
	if qpGet(q.context[:], 0x1c5, 1) != 0 {
		ecn = byte(qpGet(q.context[:], 0x1c8, 2))
	}
	return
}
