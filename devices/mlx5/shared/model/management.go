// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
)

// AccessManagementRegister adapts the MFT register transport to this function's
// existing ACCESS_REG implementation. It executes in the serialized frontend
// context; register policy, mutations and notifications remain model-owned.
func (m *Model) AccessManagementRegister(id uint16, write bool, payload []byte) byte {
	if len(payload) == 0 || len(payload) > 512 || len(payload)%4 != 0 {
		return 7
	}
	in, out := make([]byte, 16+len(payload)), make([]byte, 16+len(payload))
	binary.BigEndian.PutUint16(in, 0x805)
	if !write {
		binary.BigEndian.PutUint16(in[6:], 1)
	}
	binary.BigEndian.PutUint16(in[10:], id)
	copy(in[16:], payload)
	if err := m.accessRegister(in, out); err != nil {
		return 7
	}
	copy(payload, out[16:])
	switch out[0] {
	case 0:
		return 0
	case 2:
		return 4 // Unsupported register/opcode.
	case 3:
		return 7 // Invalid parameter.
	case 5:
		return 8 // Resource unavailable (MFT return_by_reg_status); bounded retry.
	case 6:
		return 1 // Resource busy.
	case 4:
		return 6 // Function disabled/busy.
	default:
		return 7
	}
}
