// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import "github.com/NVIDIA/vmctl/devices/mlx5/shared/privilege"

// Managed hosts already lack board/port ownership in this profile. Exposing its
// fixed policy does not introduce mutable privilege or grant an SF DPU authority.
func (m *Model) managementRole() privilege.Role {
	if m.embedded && m.sf == nil {
		return privilege.DPU
	}
	return privilege.Host
}
func (m *Model) managementMode() privilege.Mode {
	if !m.connectX9 {
		return privilege.ZeroTrust
	}
	if m.parent != nil {
		return m.parent.managementMode()
	}
	if m.embedded || m.managedHost {
		return privilege.ZeroTrust
	}
	return privilege.TrustedHost
}
func (m *Model) canManageBoard() bool {
	return (!m.connectX9 || m.sf == nil) && privilege.CanManage(m.managementRole(), m.managementMode())
}
func (m *Model) privilegeRegister(id uint16, write bool, in, out []byte) bool {
	switch id {
	case 0x9034, 0x904a, 0x9030, 0x9024:
	default:
		return false
	}
	if len(in) < 16 || len(out) != len(in) {
		return false
	}
	data := append([]byte(nil), in[16:]...)
	status, handled := privilege.StaticRegister(m.managementRole(), m.managementMode(), id, write, data)
	if !handled {
		return false
	}
	copy(out[16:], data)
	switch status {
	case 0:
	case 6:
		if m.connectX9 {
			m.resourceFailure(out, 2)
		} else {
			m.resourceFailure(out, 3)
		}
	default:
		m.resourceFailure(out, 3)
	}
	return true
}
