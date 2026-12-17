// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import "github.com/NVIDIA/vmctl/devices/mlx5/shared/nvconfig"

func (m *Model) fixedLinkRegister(id uint16, write bool, in, out []byte) bool {
	if id != 0x9030 && id != 0x9024 || len(in) < 16 || len(in) != len(out) {
		return false
	}
	data := append([]byte(nil), in[16:]...)
	status, handled := nvconfig.FixedEthernetRegister(m.canManageBoard(), id, write, data)
	if !handled {
		status, handled = nvconfig.NoOptionROMRegister(m.canManageBoard(), id, write, data)
		if !handled {
			return false
		}
	}
	copy(out[16:], data)
	if status != 0 {
		m.resourceFailure(out, 3)
	}
	return true
}
