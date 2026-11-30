// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import "github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"

// SetLinkRateMbps configures the nominal emulated port rate before guest
// initialization. It is independent of achieved host/emulator throughput.
// PTYS expresses data_rate_oper in units of 100 Mb/s; the PCC pacer supports
// rates through 1 Tb/s. Reset retains this attachment configuration.
func (m *Model) SetLinkRateMbps(rate uint32) error {
	if m.initialized || m.parent != nil {
		return dpa.ErrBusy
	}
	if rate < 100 || rate > 1000000 || rate%100 != 0 {
		return dpa.ErrRange
	}
	m.linkRateMbps = rate
	return nil
}
func (m *Model) portLineRateBPS() uint64 {
	if m.parent != nil {
		return m.parent.portLineRateBPS()
	}
	if m.linkRateMbps == 0 {
		return 1000000000
	}
	return uint64(m.linkRateMbps) * 1000000
}
