// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import "encoding/binary"

// userNICIdentity implements the read-only NIC capability group consumed by
// DOCA's BlueField discovery. It grants no access to board configuration or
// another function's registers. Identity is independent of DMA support.
func (m *Model) userNICIdentity(in, out []byte) error {
	if !m.enabled {
		m.resourceFailure(out, 4)
		return nil
	}
	if len(in) < 16 || len(out) < 16 {
		m.resourceFailure(out, 3)
		return nil
	}
	uid := binary.BigEndian.Uint16(in[2:4])
	if uid != 0 && !m.userContexts[uid] {
		m.resourceFailure(out, 5)
		return nil
	}
	if !allZero(in[4:6]) || binary.BigEndian.Uint16(in[6:8]) != 1 ||
		!allZero(in[8:10]) || !allZero(in[12:16]) {
		m.resourceFailure(out, 3)
		return nil
	}
	switch binary.BigEndian.Uint16(in[10:12]) {
	case 0xc00d: // NIC_CAP: NAMD identity discovery is implemented.
		if len(in) != 144 || len(out) != 144 || !allZero(in[16:]) {
			m.resourceFailure(out, 3)
			return nil
		}
		out[17] = 1
	case 0xc01c: // NAMD, capability group 2: BlueField identity.
		if len(in) != 80 || len(out) != 80 || !allZero(in[16:20]) ||
			binary.BigEndian.Uint32(in[20:24]) != 2 || !allZero(in[24:]) {
			m.resourceFailure(out, 3)
			return nil
		}
		out[16] = 0x80 // Identity field is valid.
		if !m.connectX9 {
			out[48] = 0x80
		}
	default:
		m.resourceFailure(out, 2)
	}
	return nil
}
