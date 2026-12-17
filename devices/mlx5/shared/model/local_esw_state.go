// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import "encoding/binary"

func (m *Model) uplinkAvailable() bool {
	return m.managedUplink != nil && m.port.admin == 1 && m.port.uplinkAdmin != 0
}
func (m *Model) managerAvailable() bool {
	return m.port.vportAdmin != 0 && m.port.eswAdmin != 0
}

// The uplink selector addresses the local port, never a host NIC observation.
// The transport supplies attachment presence, not physical PHY negotiation.
func (m *Model) localESWState(op uint16, in, out []byte) error {
	defer m.syncPhysicalPort()
	modifier := binary.BigEndian.Uint16(in[6:8])
	port := binary.BigEndian.Uint16(in[10:12])
	self := in[8] == 0 && port == 0
	manager := in[8] == 0x80 && port == managerVport
	if len(in) != 16 || !allZero(in[4:6]) || in[9] != 0 || !allZero(in[12:15]) || modifier == 2 && !self || modifier == 1 && !self && !manager {
		out[0] = 3
		return nil
	}
	admin := &m.port.eswAdmin
	if modifier == 2 {
		admin = &m.port.uplinkAdmin
	}
	if op == 0x751 {
		next := in[15] >> 4
		if binary.BigEndian.Uint16(in[2:4]) != 0 || next > 2 || in[15]&15 != 0 {
			out[0] = 3
			return nil
		}
		wasUp := m.linkUp()
		*admin = next
		if modifier == 1 {
			return m.notifyPortChange(wasUp)
		}
		return nil
	}
	if in[15] != 0 {
		out[0] = 3
		return nil
	}
	up := m.linkUp()
	if modifier == 2 {
		up = m.uplinkAvailable()
	}
	out[15] = *admin << 4
	if up {
		out[15] |= 1
	}
	return nil
}
