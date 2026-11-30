// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import "github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"

// pccWorkerReady checks runtime liveness independently of configuration
// ownership. A running operational state includes a worker waiting for its
// next CQ notification. Initial activation may additionally require CQ arming;
// subsequent events can arrive while the worker is already processing a batch.
func (m *Model) pccWorkerReady(owner uint16, process dpa.Handle, cq *completionQueue, requireArmed bool) error {
	if cq == nil || cq.owner != owner || cq.dpaThread == 0 || m.dpaProcesses == nil {
		return dpa.ErrPermission
	}
	worker, ok := m.dpaThreads[cq.dpaThread]
	if !ok || worker.owner != owner || worker.process != process {
		return dpa.ErrPermission
	}
	if _, exited, err := m.dpaProcesses.Status(owner, process); err != nil {
		return err
	} else if exited {
		return dpa.ErrClosed
	}
	state, err := m.dpaProcesses.ThreadStatus(owner, process, worker.state)
	if err != nil {
		return err
	}
	if state != dpa.ThreadRunning {
		return dpa.ErrClosed
	}
	if requireArmed && !cq.armed {
		return dpa.ErrBusy
	}
	return nil
}
