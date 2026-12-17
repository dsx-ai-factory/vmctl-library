// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/nvconfig"
)

// fixedCPURegister exposes this board's immutable embedded-CPU mode, using the
// same profile as BF3. It creates no pending configuration or persistent state.
func (m *Model) fixedCPURegister(id uint16, write bool, in, out []byte) bool {
	switch id {
	case 0x9034: // MNVGC: factory and current-setting reads.
		if write || len(in) != 32 || len(out) != 32 || !allZero(in[16:]) {
			m.resourceFailure(out, 3)
			return true
		}
		binary.BigEndian.PutUint32(out[16:], 3)
		return true
	case 0x9030, 0x9024:
		if len(in) < 16 || len(out) != len(in) {
			return false
		}
		data := append([]byte(nil), in[16:]...)
		status, handled := nvconfig.FixedRegister(m.embedded && m.parent == nil && m.sf == nil, id, write, data, func(kind uint32) (nvconfig.FixedProfile, bool) {
			value, ok := nvconfig.EmbeddedCPU(kind)
			return nvconfig.FixedProfile{Value: value, MatchingWrite: kind == nvconfig.InternalCPU}, ok
		})
		if !handled {
			return false
		}
		copy(out[16:], data)
		if status != 0 {
			m.resourceFailure(out, 3)
		}
		return true
	}
	return false
}

// ConfigurePCIInventory binds NV readback to actual pre-probe native geometry.
func (m *Model) ConfigurePCIInventory(sriov bool) {
	if !m.enabled {
		m.nvSRIOV = sriov
	}
}
func (m *Model) fixedPCIRegister(id uint16, write bool, in, out []byte) bool {
	if id != 0x9030 && id != 0x9024 || len(in) < 16 || len(in) != len(out) {
		return false
	}
	geometry := m.SFGeometry()
	p := nvconfig.FixedPCI{VFs: m.hostVFMax, MaxVFs: MaxVFs, SFs: geometry.Count, SFLogSizeKiB: geometry.LogSizeKiB, Vectors: MSIXVectors, SRIOV: m.nvSRIOV}
	data := append([]byte(nil), in[16:]...)
	status, handled := nvconfig.FixedRegister(m.embedded && m.parent == nil && m.sf == nil, id, write, data, p.Lookup)
	if !handled {
		return false
	}
	copy(out[16:], data)
	if status != 0 {
		m.resourceFailure(out, 3)
	}
	return true
}

func (m *Model) fixedIdentityRegister(id uint16, write bool, in, out []byte) bool {
	if id != 0x9030 && id != 0x9024 || len(in) < 16 || len(in) != len(out) {
		return false
	}
	data := append([]byte(nil), in[16:]...)
	status, handled := nvconfig.FixedRegister(false, id, write, data, func(kind uint32) (nvconfig.FixedProfile, bool) {
		mac := m.port.mac
		if m.deviceGUID != 0 {
			var board [8]byte
			binary.BigEndian.PutUint64(board[:], m.deviceGUID)
			copy(mac[:], board[2:])
		}
		guid := m.deviceGUID
		if guid == 0 {
			guid = get(m.port.context[:], "nic_vport_context", "node_guid")
		}
		if profile, ok := nvconfig.Identity(kind, mac, guid); ok {
			return profile, true
		}
		return nvconfig.FixedProfile{}, false
	})
	if !handled {
		return false
	}
	copy(out[16:], data)
	if status != 0 {
		m.resourceFailure(out, 3)
	}
	return true
}
