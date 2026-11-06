// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package management

import "encoding/binary"

// MFRL (Management Firmware Reset Level) field layout, second dword
// (Linux mlx5_ifc_mfrl_reg_bits; the first dword is reserved):
//
//	bit  30     pci_rescan_required
//	bit  29     pci_sync_for_fw_update_start
//	bits 28..27 pci_sync_for_fw_update_resp
//	bits 26..24 rst_type_sel
//	bits 23..21 pci_reset_req_method
//	bits 19..16 reset_state
//	bits 15..8  reset_type (supported types, one bit per type)
//	bits  7..0  reset_level (supported levels, one bit per level)
const (
	mfrlSize = 8

	// mfrlLevelWarmReboot is the only level the model offers: the new
	// firmware state takes effect when the host reboots, which restarts the
	// emulated device with it. There is no live-patch (level 0) and no
	// in-place PCI reset (level 3).
	mfrlLevelWarmReboot = 1 << 6
	// mfrlTriggerPCILink is reset trigger 3, a PCIe link toggle or hot reset.
	// mlxconfig's set commands request PERST together with it (mstflint
	// GenericCommander::loadConfigurationGetStr), arming the reset for the
	// next reboot; the model accepts that pairing and nothing else with it.
	mfrlTriggerPCILink = 1 << 3
	// mfrlTypeFullChip is reset type 0, a full chip reset.
	mfrlTypeFullChip = 1 << 0

	mfrlResetLevelMask = 0xff
	mfrlResetTypeShift = 8
	mfrlResetTypeMask  = 0xff << mfrlResetTypeShift
	mfrlResetStateMask = 0xf << 16
)

// mfrl answers MFRL. A GET reports the supported reset levels and types, an
// idle reset state, and no PCI rescan or synchronized-reset request: the
// device never resets on its own, so mlxfwreset's query and status see a
// device whose pending firmware state needs a host reboot. A SET requesting
// the supported warm-reboot level with a full-chip reset is accepted and has
// no immediate effect, as on hardware the reset happens when the host
// reboots; so is the warm-reboot level with the PCIe link trigger, which
// mlxconfig sends after every set. Other levels, types and the PCI
// synchronization handshake are rejected as bad parameters.
func mfrl(write bool, data []byte) byte {
	if len(data) != mfrlSize {
		return 7
	}
	if !write {
		clear(data)
		binary.BigEndian.PutUint32(data[4:], mfrlTypeFullChip<<mfrlResetTypeShift|mfrlLevelWarmReboot)
		return 0
	}
	if binary.BigEndian.Uint32(data) != 0 {
		return 7
	}
	word := binary.BigEndian.Uint32(data[4:])
	level := word & mfrlResetLevelMask
	// reset_type and reset_state are read-only; everything else is a request.
	request := word &^ (mfrlResetLevelMask | mfrlResetTypeMask | mfrlResetStateMask)
	// The warm-reboot level, alone or with mlxconfig's PCIe link trigger, a
	// full-chip reset (rst_type_sel 0) and no PCI synchronization or rescan
	// fields.
	if level != mfrlLevelWarmReboot && level != mfrlLevelWarmReboot|mfrlTriggerPCILink || request != 0 {
		return 7
	}
	return 0
}
