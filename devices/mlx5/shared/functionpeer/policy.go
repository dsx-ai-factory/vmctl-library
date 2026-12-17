// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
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
		e.discardVFPackets()
		e.Discard()
	}
	e.SetEnabled(e.gate) // Publish HCA enable and vport policy atomically.
	e.notify()
}

// AdaptiveRetry is meaningful only for the current authenticated grant.
func (e *Endpoint) AdaptiveRetry() bool { return e.connected && e.host.AdaptiveRetry() }
func (e *Endpoint) SetAdaptiveRetry(enabled bool) {
	if !e.manager || e.adaptiveRetry == enabled {
		return
	}
	e.adaptiveRetry = enabled
	e.SetEnabled(e.gate)
	e.notify()
}

// TxWindow is meaningful only for the current authenticated grant.
func (e *Endpoint) TxWindow() bool { return e.connected && e.host.TxWindow() }
func (e *Endpoint) SetTxWindow(enabled bool) {
	if !e.manager || e.txWindow == enabled {
		return
	}
	e.txWindow = enabled
	e.SetEnabled(e.gate)
	e.notify()
}
