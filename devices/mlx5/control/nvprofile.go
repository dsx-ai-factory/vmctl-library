// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package control

import "encoding/binary"

const (
	NVBaseMACGUID    uint32 = 0x00000002
	NVBaseMACGUIDCap uint32 = 0x00000003
	NVInternalCPUCap uint32 = 0x0000000d
	NVPower          uint32 = 0x00000088
	NVPowerCap       uint32 = 0x00000089
	NVPFPCI          uint32 = 0x03000080
	NVLinkPort1      uint32 = 0x01010012
	NVLinkPort2      uint32 = 0x01020012

	// Expansion-ROM (FlexBoot/UEFI) TLVs, as named in MFT's mlxconfig
	// database. They are software-to-software records: mlxconfig treats them
	// as supported whatever MNVQC reports and reads them on every query, so a
	// missing record fails `mlxconfig q`. The ROM capability record is global;
	// the others are per host PF and keep their host/function selector.
	NVROMCap            uint32 = 0x00000101 // nv_rom_cap
	NVROMBootConf2      uint32 = 0x03000195 // nv_rom_boot_conf2
	NVROMUEFIConf       uint32 = 0x03000196 // nv_rom_uefi_conf
	NVROMDebugLevel     uint32 = 0x03000202 // nv_rom_debug_level
	NVROMUEFIDebugLevel uint32 = 0x03000206 // nv_rom_uefi_debug_level
	NVROMBootConf1      uint32 = 0x03000221 // nv_rom_boot_conf1
	NVROMIBBootConf     uint32 = 0x03000222 // nv_rom_ib_boot_conf

	// nvPF1 is the class-3 (per host PF) type-index bit that selects PF1 of
	// host 0. Without it, a class-3 type addresses PF0.
	nvPF1 uint32 = 1 << 10
)

// nvROMPF reports whether kind is a modeled expansion-ROM TLV of host 0's
// PF0 or PF1, the two functions this board exposes.
func nvROMPF(kind uint32) bool {
	switch kind &^ nvPF1 {
	case NVROMBootConf2, NVROMUEFIConf, NVROMDebugLevel, NVROMUEFIDebugLevel, NVROMBootConf1, NVROMIBBootConf:
		return true
	}
	return false
}

// NVSupport is the MNVQC read/write mask for the modeled TLVs. Class-3
// records retain their encoded host/function selector in the storage key.
func NVSupport(kind uint32) uint32 {
	switch kind {
	case NVHostPrivilege, NVInternalCPU, NVGlobalPCI, NVPower, NVLinkPort1, NVLinkPort2:
		return 3
	case NVGlobalPCICap, NVInternalCPUCap, NVPowerCap, NVBaseMACGUID, NVBaseMACGUIDCap, NVROMCap:
		return 1
	}
	if kind == NVPFPCI || kind == NVPFPCI|nvPF1 {
		return 3
	}
	// mlxconfig treats every expansion-ROM TLV as writable and ignores
	// support_rd and support_wr for them (mstflint TLVConf::isFWSupported),
	// so `mlxconfig set` writes ROM parameters with MNVDA. The model keeps
	// those records as next-boot values, like other NV TLVs; no modeled boot
	// ROM acts on them. mlxconfig never writes capability TLVs, so nv_rom_cap
	// stays read-only.
	if nvROMPF(kind) {
		return 3
	}
	return 0
}

// NVVersion is the TLV version that MNVQC reports. mlxconfig gets the
// version of an expansion-ROM TLV only from MNVQC and does not show a
// parameter whose supported_from_version is higher (mstflint
// mlxcfg_tlv.cpp, TLVConf::query and TLVConf::checkRules). These are the
// TLV versions in mstflint's mlxconfig_host.db: nv_rom_boot_conf1 is
// version 1 (it adds BOOT_RETRY_CNT) and nv_rom_boot_conf2 is version 2.
// The other modeled TLVs are version 0 in that database.
func NVVersion(kind uint32) uint32 {
	if !nvROMPF(kind) {
		return 0
	}
	switch kind &^ nvPF1 {
	case NVROMBootConf1:
		return 1
	case NVROMBootConf2:
		return 2
	}
	return 0
}

func nvProfile(kind uint32) []byte {
	words := func(values ...uint32) []byte {
		out := make([]byte, len(values)*4)
		for i, value := range values {
			binary.BigEndian.PutUint32(out[i*4:], value)
		}
		return out
	}
	switch kind {
	case NVInternalCPUCap:
		return words(1<<30|1<<25, 0, 0, 0)
	case NVPowerCap:
		return words(2 | 1<<21)
	case NVPower:
		return words(1 << 20)
	case NVLinkPort1, NVLinkPort2:
		return words(2 << 2) // Ethernet only, two physical ports.
	case NVPFPCI, NVPFPCI | nvPF1:
		return words(10<<24|1<<23|63, 228, 0, 0)
	}
	// Expansion-ROM records. mstflint's mlxconfig_host.db gives their
	// layouts and versions but no default values: mlxconfig shows what the
	// device returns for a DEFAULT (factory) read. The values below are a
	// model choice for an enabled PXE/UEFI boot ROM with all debug logging
	// off. They do not come from a hardware capture.
	if kind == NVROMCap {
		// Set: each capability bit that a mlxconfig_host.db parameter
		// depends on, except boot_legacy_interrupt_disable_supported, so
		// that `mlxconfig q` shows those parameters:
		//   bit 31 boot_ip_ver: IP_VER.
		//   bit 29 flexboot_debug_en: BOOT_DBG_LOG and BOOT_DBG_LOG_*.
		//   bit 28 uefi_logs_en: UEFI_LOGS and the UEFI debug parameters.
		//   bit 27 lacp_config_en: BOOT_LACP_DIS.
		//   bit 26 hii_config_en: UEFI_HII_EN.
		// Clear:
		//   bit 30 boot_debug_log_en: no mlxconfig parameter depends on it.
		//   bit 25 uefi_undi_config_en: it gates nv_rom_uefi_conf.uefi_undi_en,
		//     which mlxconfig_host.db does not define.
		//   bit 23 legacy_boot_wo_failover_supported: model choice; the
		//     database describes it as the gate for the PXE_WO_FAIL_ISCSI and
		//     ISCSI_WO_FAIL_PXE values of LEGACY_BOOT_PROTOCOL.
		//   bit 22 boot_legacy_interrupt_disable_supported: model choice;
		//     mlxconfig then hides BOOT_INTERRUPT_DIS.
		//   bit 21 uefi_proto_over_ctrl: it gates only nv_rom_ini, which
		//     the model does not serve.
		return words(1<<31 | 1<<29 | 1<<28 | 1<<27 | 1<<26)
	}
	if !nvROMPF(kind) {
		return nil
	}
	switch kind &^ nvPF1 {
	case NVROMBootConf1:
		// boot_option_rom_en, boot_lacp_dis, legacy_boot_protocol PXE,
		// boot_vlan 1; VLAN, retries and legacy-interrupt disable off.
		return words(1<<31 | 1<<29 | 1<<16 | 1)
	case NVROMUEFIConf:
		return words(1 << 31) // hii_en
	case NVROMBootConf2, NVROMUEFIDebugLevel, NVROMIBBootConf:
		// IPv4, no UNDI network wait; UEFI logs off; P_Key 0.
		return words(0)
	case NVROMDebugLevel:
		return words(0, 0, 0) // FlexBoot debug logging off.
	}
	return nil
}

func validNVProfile(kind uint32, data []byte) bool {
	w := func(offset int) uint32 { return binary.BigEndian.Uint32(data[offset:]) }
	switch kind {
	case NVPower:
		// Resources are allocated for the device's fixed two-port profile.
		return len(data) == 4 && w(0) == 1<<20
	case NVLinkPort1, NVLinkPort2:
		return len(data) == 4 && w(0) == 2<<2
	case NVPFPCI, NVPFPCI | nvPF1:
		// The hardware profile has 63 one-MiB SFs and 228 vectors. As on BlueField-3, next-boot configuration may
		// reserve fewer SFs (PF_TOTAL_SF below 63) within that capacity, but not more.
		return len(data) == 16 && w(0)&^0xffff == 10<<24|1<<23 && w(0)&0xffff <= 63 && w(4) == 228 && w(8) == 0 &&
			w(12) == 0
	}
	if nvROMPF(kind) {
		// mlxconfig checks ROM parameter values against its database before
		// it writes. No modeled component consumes them, so any record of
		// the TLV's size is kept.
		return len(data) == len(nvProfile(kind))
	}
	return false
}
