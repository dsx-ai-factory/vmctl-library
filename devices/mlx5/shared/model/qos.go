// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	portqos "github.com/NVIDIA/vmctl/devices/mlx5/shared/qos"
)

// qosRegister shares state between kernel ACCESS_REG and MFT management access.
// Only the embedded PF switch manager may configure the physical port.
func (m *Model) qosRegister(id uint16, write bool, in, out []byte) bool {
	// SF netdevs query physical pause state through mlx5_query_port_pause.
	// Only this read is delegated; writes and other management registers retain
	// the switch-manager ownership checks below.
	if !write && id == portqos.PFCC && m.sf != nil && m.parent != nil {
		return m.parent.qosRegister(id, false, in, out)
	}
	n := portqos.RegisterSize(id)
	if n == 0 {
		return false
	}
	if !m.embedded || !m.eswitchManager || m.parent != nil || m.sf != nil || binary.BigEndian.Uint16(in[2:4]) != 0 || len(in) != 16+n || len(out) != 16+n {
		m.resourceFailure(out, 3)
		return true
	}
	before := m.portQoS
	if status := m.portQoS.Access(id, write, in[16:], out[16:]); status != 0 {
		m.resourceFailure(out, status)
	}
	if before != m.portQoS && m.notifier != nil {
		m.notifier.Notify()
	}
	return true
}

func (m *Model) congestionCommand(op uint16, in, out []byte) error {
	if !m.enabled || !m.initialized {
		m.resourceFailure(out, 4)
		return nil
	}
	if !m.embedded || !m.eswitchManager || m.parent != nil || m.sf != nil {
		m.resourceFailure(out, 3)
		return nil
	}
	if uid := binary.BigEndian.Uint16(in[2:4]); uid != 0 {
		if (op != 0x822 && op != 0x823) || !m.userContexts[uid] {
			m.resourceFailure(out, 3)
			return nil
		}
		in = bytes.Clone(in)
		clear(in[2:4])
	}
	if status := m.portQoS.Congestion(op, in, out); status != 0 {
		m.resourceFailure(out, status)
	}
	return nil
}

// AdaptiveRetransmission follows the owning PF for VF/SF packet execution.
func (m *Model) AdaptiveRetransmission() bool {
	if m.parent != nil {
		return m.parent.AdaptiveRetransmission()
	}
	return m.portQoS.AdaptiveRetransmission
}

// SetRemoteAdaptiveRetransmission applies an authenticated native policy snapshot.
// This grants no management-register authority to the host.
func (m *Model) SetRemoteAdaptiveRetransmission(enabled bool) {
	if !m.embedded && m.parent == nil {
		m.portQoS.AdaptiveRetransmission = enabled
	}
}

// TxWindow follows the owning PF for VF/SF packet execution.
func (m *Model) TxWindow() bool {
	if m.parent != nil {
		return m.parent.TxWindow()
	}
	return m.portQoS.TxWindow
}

// SetRemoteTxWindow applies an authenticated native policy snapshot.
// This grants no management-register authority to the host.
func (m *Model) SetRemoteTxWindow(enabled bool) {
	if !m.embedded && m.parent == nil {
		m.portQoS.TxWindow = enabled
	}
}
