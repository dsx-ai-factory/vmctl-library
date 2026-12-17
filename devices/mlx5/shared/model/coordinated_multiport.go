// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"fmt"

	"github.com/NVIDIA/vmctl/devices/mlx5/shared/command"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/mpesw"
)

// ConfigureMultiportControl binds PF0's LAG lifecycle before probe. It does not
// advertise LAG/shared-FDB capabilities: those additionally require the native
// sibling transport and steering implementation. Production attachments must wire those paths before enabling driver discovery.
func (m *Model) ConfigureMultiportControl(backend mpesw.Backend) error {
	if m.multiportUplink != nil || backend == nil || m.enabled || m.initialized || !m.embedded || !m.eswitchManager || m.connectX9 || m.plane != 0 || m.multiport != nil {
		return fmt.Errorf("invalid or late BF4 multiport control configuration")
	}
	m.multiport = mpesw.New(backend)
	return nil
}

func (m *Model) coordinatedMultiportCommand(op uint16, in, out []byte) error {
	if len(in) < 8 {
		m.resourceFailure(out, 0x50)
		return nil
	}
	if len(out) < 16 {
		m.resourceFailure(out, 0x51)
		return nil
	}
	if !m.embedded || !m.eswitchManager || m.connectX9 || m.plane != 0 || m.multiport == nil {
		m.resourceFailure(out, 2)
		return nil
	}
	uid := binary.BigEndian.Uint16(in[2:4])
	if uid != 0 && (op != mpesw.Query || !m.userContexts[uid]) {
		m.resourceFailure(out, 3)
		return nil
	}
	if !m.enabled || !m.initialized {
		m.resourceFailure(out, 4)
		return nil
	}
	// LAG commands use only their inline context and response. This bound also
	// ensures deferred completion never retains guest mailbox pointers.
	if len(out) != 16 {
		m.resourceFailure(out, 3)
		return nil
	}
	if status := m.multiport.Command(op, in, out); status != 0 {
		if status == mpesw.Pending {
			return command.ErrPending
		}
		m.resourceFailure(out, status)
	}
	return nil
}

// ConfigureMultiportDriver enables discovery for an explicitly wired two-PF
// shared switch. The PF0 command controller and both forwarding links must be
// installed first. Packet authority still requires a live coordinated LAG.
func (m *Model) ConfigureMultiportDriver() error {
	if m.connectX9 || !m.embedded || !m.eswitchManager || m.plane > 1 || m.enabled || m.initialized || m.multiportForward == nil || m.plane == 0 && m.multiport == nil || m.multiportDriver {
		return fmt.Errorf("incomplete or late BF4 shared-switch configuration")
	}
	m.multiportDriver = true
	m.caps = m.maximumCaps()
	m.initPort()
	return nil
}

// MultiportAvailable admits the transport only while the configured owner HCA
// is initialized. It does not activate forwarding or recreate a kernel LAG.
func (m *Model) MultiportAvailable() bool {
	return m.multiportDriver && m.enabled && m.initialized && m.embedded && m.eswitchManager && !m.connectX9 && m.multiportForward != nil && m.plane == m.multiportForward.plane
}
