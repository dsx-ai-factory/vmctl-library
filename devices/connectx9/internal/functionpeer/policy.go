// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: Apache-2.0
package functionpeer

// Admin is meaningful only with the current authenticated HCA grant.
func (e *Endpoint) Admin() byte {
	if !e.connected {
		return 0
	}
	return e.host.Admin()
}
func (e *Endpoint) SetAdmin(admin byte) {
	if !e.manager || admin > 2 {
		return
	}
	e.admin = admin
	if admin == 0 {
		e.Discard()
	}
	e.SetEnabled(e.gate) // Publish HCA enable and vport policy atomically.
	e.notify()
}
