// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package functionpeer

import "github.com/NVIDIA/vmctl/devices/mlx5/shared/functioncontrol"

func (e *Endpoint) SetLocalVport(v functioncontrol.VportSnapshot) {
	if e.manager {
		return
	}
	v.Nonce = 0
	if !e.localVportSet || v != e.localVport {
		e.localVportSet = true
		e.localVport = v
		e.vportDirty = true
		e.notify()
	}
}
func (e *Endpoint) RemoteVport() (functioncontrol.VportSnapshot, bool) {
	return e.remoteVport, e.manager && (e.connected || e.checkpointPending) && e.vportValid
}
