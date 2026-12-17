// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import "github.com/NVIDIA/vmctl/devices/mlx5/shared/preboot"

type prebootState = preboot.State
type prebootRing = preboot.Ring

func (m *Model) prebootHost() preboot.Host {
	h := preboot.Host{DMAFailure: dmaFailure, MAC: m.port.mac, Available: func() bool { return m.functionAvailable() && m.firmwareStatus.Load()&1 == 0 }, LinkUp: m.linkUp, Memory: m.memory, Link: m.link, Trace: m.ResourceTrace}
	if m.notifier != nil {
		h.Notify = m.notifier.Notify
	}
	h.SetActive = func(active bool) bool {
		if active && (m.enabled || m.initialized) {
			return false
		}
		m.enabled, m.initialized = active, active
		m.notifyVportObservation()
		return true
	}
	return h
}
func (m *Model) ReadPreboot(address uint32) uint32  { return m.preboot.Read(m.prebootHost(), address) }
func (m *Model) WritePreboot(address, value uint32) { m.preboot.Write(m.prebootHost(), address, value) }
func (m *Model) prebootDoorbell(offset, value uint64, size uint32) {
	m.preboot.Doorbell(m.prebootHost(), offset, value, size)
}
func (m *Model) handlePreboot() error { return m.preboot.Handle(m.prebootHost()) }
