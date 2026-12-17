// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import "encoding/binary"

func (m *Model) SetHostAdminPublisher(publish func(byte)) {
	if !m.embedded {
		return
	}
	m.hostAdminPublisher = publish
	if publish != nil {
		publish(m.remoteAdmin)
	}
}
func (m *Model) setRemoteAdmin(admin byte) {
	m.remoteAdmin = admin
	if m.embedded && m.hostAdminPublisher != nil {
		m.hostAdminPublisher(admin)
	}
}

// SetHostControl applies a single authenticated grant/policy snapshot. HCA
// readiness stays separate from packet admission and reported carrier.
func (m *Model) SetHostControl(enabled bool, admin byte) error {
	if !m.managedHost || admin > 2 {
		return nil
	}
	wasUp := m.linkUp()
	m.hostEnabled, m.hostAdmin = enabled, admin
	return m.notifyPortChange(wasUp)
}
func (m *Model) transportAvailable() bool {
	return m.functionAvailable() && (!m.managedHost || m.hostAdmin != 0)
}
func (m *Model) remoteAdminCommand(op uint16, in, out []byte) error {
	if len(in) != 16 || !allZero(in[4:6]) || !allZero(in[12:15]) {
		out[0] = 3
		return nil
	}
	if op == 0x751 {
		admin := in[15] >> 4
		if binary.BigEndian.Uint16(in[2:4]) != 0 || in[15]&15 != 0 || admin > 2 {
			out[0] = 3
			return nil
		}
		m.setRemoteAdmin(admin)
		return nil
	}
	if in[15] != 0 {
		out[0] = 3
		return nil
	}
	out[15] = m.remoteAdmin << 4
	if m.remoteVportPresent && m.remoteVport.Up && m.hostEnabled && m.remoteAdmin != 0 {
		out[15] |= 1
	}
	return nil
}
