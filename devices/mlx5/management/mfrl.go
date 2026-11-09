// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package management

import "encoding/binary"

// MFRL (Management Firmware Reset Level) field layout, second dword
// (mstflint reg_access_hca_mfrl_reg_ext; the first dword is reserved):
//
//	bit  31     pci_rescan_required (read-only)
//	bits 30..29 pci_sync_for_fw_update_start
//	bits 28..27 pci_sync_for_fw_update_resp
//	bits 26..24 rst_type_sel
//	bits 23..21 pci_reset_req_method
//	bits 19..16 reset_state (read-only)
//	bits 15..8  reset_type (read-only; supported types, one bit per type)
//	bits  7..0  reset_level (supported levels, one bit per level)
//
// Linux mlx5_ifc_mfrl_reg_bits leaves bit 31 reserved and gives
// pci_sync_for_fw_update_start only bit 29.
const (
	mfrlSize = 8

	// mfrlLevelWarmReboot is the only level the model offers. Saved NV
	// configuration takes effect when the primary DPU's device authority
	// starts again, that is when the DPU VM starts and the device attaches.
	// DPF's system-level reset restarts the DPU with the host; a reboot of the
	// host VM alone does not. There is no live-patch (level 0) and no
	// in-place PCI reset (level 3).
	mfrlLevelWarmReboot = 1 << 6
	// mfrlTriggerPCILink is reset trigger 3, a PCIe link toggle or hot reset.
	// mlxconfig's set commands request PERST together with it (mstflint
	// GenericCommander::loadConfigurationGetStr), arming the reset for the
	// next reboot; the model accepts that pairing and nothing else with it.
	mfrlTriggerPCILink = 1 << 3
	// mfrlTypeFullChip is reset type 0, a full chip reset.
	mfrlTypeFullChip = 1 << 0
	// mfrlPCIRescanRequired reports that the pending configuration changes
	// the device's PCI functions, so the host must enumerate them again.
	mfrlPCIRescanRequired = 1 << 31

	mfrlResetLevelMask = 0xff
	mfrlResetTypeShift = 8
	mfrlResetTypeMask  = 0xff << mfrlResetTypeShift
	mfrlResetStateMask = 0xf << 16
)

// mfrl answers MFRL. A GET reports the supported reset levels and types, an
// idle reset state and no synchronized-reset request. It sets
// pci_rescan_required when rescan is true, that is when a saved PF_TOTAL_SF,
// SR-IOV or VF count setting is pending (control.Store.PCIRescanRequired).
// mlxfwreset status then reports "Reboot external host is required" instead
// of a firmware reset command. Without pending PCI layout changes, the device
// never resets on its own, so mlxfwreset's query and status see a device
// whose pending firmware state needs a warm reboot.
//
// A SET requesting the supported warm-reboot level with a full-chip reset is
// accepted and has no effect: the model has no armed reset, and the saved
// configuration applies at the next device authority start whether or not a
// reset was requested. So is the warm-reboot level with the PCIe link
// trigger, which mlxconfig sends after every set. Other levels, types and the PCI
// synchronization handshake are rejected as bad parameters.
func mfrl(write, rescan bool, data []byte) byte {
	if len(data) != mfrlSize {
		return 7
	}
	if !write {
		clear(data)
		word := uint32(mfrlTypeFullChip<<mfrlResetTypeShift | mfrlLevelWarmReboot)
		if rescan {
			word |= mfrlPCIRescanRequired
		}
		binary.BigEndian.PutUint32(data[4:], word)
		return 0
	}
	if binary.BigEndian.Uint32(data) != 0 {
		return 7
	}
	word := binary.BigEndian.Uint32(data[4:])
	level := word & mfrlResetLevelMask
	// pci_rescan_required, reset_type and reset_state are read-only;
	// everything else is a request.
	request := word &^ (mfrlPCIRescanRequired | mfrlResetLevelMask | mfrlResetTypeMask | mfrlResetStateMask)
	// The warm-reboot level, alone or with mlxconfig's PCIe link trigger, a
	// full-chip reset (rst_type_sel 0) and no PCI synchronization fields.
	if level != mfrlLevelWarmReboot && level != mfrlLevelWarmReboot|mfrlTriggerPCILink || request != 0 {
		return 7
	}
	return 0
}
