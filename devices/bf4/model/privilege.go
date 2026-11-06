// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"github.com/nvidia-dev/vmctl/shared/mlx5/privilege"
)

// BF4 currently implements an immutable zero-trust management policy. As with
// BF3's parameter-controlled authority, matching writes are idempotent and a
// request to change the configured policy is denied. It is not a second mutable
// flag: the same policy gates management capabilities and register operations.
func (m *Model) managementRole() privilege.Role {
	if m.embedded && m.sf == nil {
		return privilege.DPU
	}
	return privilege.Host
}

func (m *Model) canManageBoard() bool {
	return privilege.CanManage(m.managementRole(), privilege.ZeroTrust)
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
	status, handled := privilege.StaticRegister(m.managementRole(), privilege.ZeroTrust, id, write, data)
	if !handled {
		return false
	}
	copy(out[16:], data)
	switch status {
	case 0:
	default:
		m.resourceFailure(out, 3)
	}
	return true
}
