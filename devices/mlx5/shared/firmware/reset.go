// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package firmware

// NoInBandResetRegister exposes MFRL for a model with no firmware-triggered
// reset mechanism. Zero reset-level/type masks advertise that absence; they do
// not report whether firmware or NV configuration needs a reboot. MFT derives
// pending changes from the separate running/selected firmware and NV inventory.
// Models must opt in explicitly; reset commands never succeed here.
// Layout: Mellanox/mstflint tools_layouts/reg_access_hca_layouts (8-byte MFRL).
func NoInBandResetRegister(reg uint16, write bool, data []byte) (byte, bool) {
	if reg != 0x9028 {
		return 0, false
	}
	if write {
		return 6, true
	}
	if len(data) != 8 || !allZero(data) {
		return 7, true
	}
	return 0, true
}
