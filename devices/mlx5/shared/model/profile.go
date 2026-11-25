// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: MIT

package model

import (
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/functioncontrol"
	"math/bits"
)

func (m *Model) queryHostFunctions(in, out []byte) error {
	// This profile has one host PF and no VFs. The disabled bit reports the
	// same policy that ENABLE/DISABLE_HCA sends to the separately owned host.
	functioncontrol.QueryInventory(in, out, m.embedded, functioncontrol.Inventory{Enabled: m.hostEnabled, NumVFs: m.remoteVFCount, TotalVFs: m.hostVFMax})
	return nil
}

// Queries are local to this function. Foreign functions use the authenticated
// host snapshot path, never the manager's HWS profile.
func (m *Model) queryExtendedCaps(group uint16, in, out []byte) {
	if len(in) != 16 || !allZero(in[4:6]) || !allZero(in[8:]) {
		m.resourceFailure(out, 3)
		return
	}
	if group == 0x20 {
		caps := m.general2Caps()
		copy(out[16:], caps[:])
		return
	}
	if group == 0x14 && m.pccReactionPoint && m.sf == nil {
		// Public device_event_cap: BE64 event bitmaps, affiliated then unaffiliated.
		binary.BigEndian.PutUint64(out[16:], 1<<0x27) // DPA process object change.
		binary.BigEndian.PutUint64(out[48:], 1<<9)    // Existing port change events.
		return
	}
	if group == 0x24 && m.pccReactionPoint && m.sf == nil {
		// Public FlexIO QUERY_HCA_CAP opmod0x49 consumes the BE16
		// model version at capability offset0x14. Version0x300 selects
		// its CX9 user ELF, implemented by the shared DPA interpreter.
		out[16+0x14], out[16+0x15] = 3, 0
		// Public dpa_capabilities_bits: 2^13 blocks of4096 bytes.
		// FlexIO derives its whole-process DUMEM key length from these.
		out[16] = 0x80 | 13 // Stable single-EU binding in the serialized DPA runtime.
		binary.BigEndian.PutUint32(out[20:], 4096)
		return
	}
	if group != 0x1b {
		m.resourceFailure(out, 2)
		return
	}
	for name, value := range map[string]uint64{
		"log_max_num_ste": hwsSTECountLog, "log_max_num_stc": hwsSTCCountLog, "log_max_num_rtc": 8,
		"log_max_num_header_modify_pattern": 8, "stc_alloc_log_max": hwsSTCAllocLog,
		"ste_alloc_log_max": hwsSTEAllocLog, "rtc_log_depth_max": 7,
		"rtc_hash_split_table": 1, "rtc_reparse_mode": 2, "rtc_index_mode": 3, "ste_format": 0x10,
	} {
		set(out[16:], "wqe_based_flow_table_cap", name, value)
	}
	if m.embedded && m.eswitchManager {
		out[47] |= 0x80 // Supported explicit FDB_RX STC jump (0x87).
		set(out[16:], "wqe_based_flow_table_cap", "fdb_unified_en", 1)
		set(out[16:], "wqe_based_flow_table_cap", "fdb_jump_to_tir_stc", 1)
	}
}

// hostMaximumCaps describes the configured physical host slot, independently
// of whether its guest frontend has booted or enabled the HCA.
func (m *Model) hostMaximumCaps() [256]byte {
	caps := generalCaps()
	set(caps[:], "cmd_hca_cap", "vhca_id", 1+2*uint64(m.plane))
	if m.remoteVFNumber != 0 {
		set(caps[:], "cmd_hca_cap", "vhca_id", uint64(16+64*uint16(m.plane)+m.remoteVFNumber))
	}
	set(caps[:], "cmd_hca_cap", "native_port_num", 1+uint64(m.plane))
	return caps
}

func (m *Model) maximumCaps() [256]byte {
	caps := m.hostMaximumCaps()
	if (m.multiportFDB != nil || m.multiportDriver) && m.embedded && m.eswitchManager && m.sf == nil {
		for name, value := range map[string]uint64{"num_lag_ports": uint64(m.multiportPortCount()), "lag_master": 1, "lag_native_fdb_selection": 1, "create_lag_when_not_master_up": 1, "port_selection_cap": 1} {
			set(caps[:], "cmd_hca_cap", name, value)
		}
	}
	if m.pccReactionPoint && m.sf == nil {
		set(caps[:], "cmd_hca_cap", "apu", 1)
		set(caps[:], "cmd_hca_cap", "event_cap", 1)
		set(caps[:], "cmd_hca_cap", "log_max_qp_sz", 11)
		// Public cmd_hca_cap local_dma(578), log_max_local_dma_size(579:5).
		caps[72] |= 0x20 | 20 // bounded 1 MiB local copy work requests.
		set(caps[:], "cmd_hca_cap", "log_max_mkey", uint64(bits.Len32(m.mkeyBudget().Total)-1))
		objects := get(caps[:], "cmd_hca_cap", "general_obj_types")
		for _, kind := range []uint16{dpa.ProcessObject, dpa.MemoryObject, dpa.ThreadObject, dpa.OutboxObject, dpa.WindowObject} {
			objects |= uint64(1) << kind
		}
		set(caps[:], "cmd_hca_cap", "general_obj_types", objects)
		set(caps[:], "cmd_hca_cap", "device_frequency_khz", dpa.ClockFrequencyKHz)
		set(caps[:], "cmd_hca_cap", "device_frequency_mhz", dpa.ClockFrequencyKHz/1000)
	}
	if m.parent != nil && m.sf == nil {
		set(caps[:], "cmd_hca_cap", "vhca_id", uint64(16+64*uint16(m.plane)+m.function))
	}
	if m.canManageBoard() {
		set(caps[:], "cmd_hca_cap", "uctx_cap", 4)
	}
	if m.sf != nil {
		set(caps[:], "cmd_hca_cap", "log_max_cq", uint64(bits.Len32(m.objectLimit(0x400))-1))
		set(caps[:], "cmd_hca_cap", "vhca_id", uint64(m.function)+1)
		set(caps[:], "cmd_hca_cap", "roce", 0)
		set(caps[:], "cmd_hca_cap", "rc", 0)
	}
	if m.sfSupported && m.eswitchManager {
		for name, value := range map[string]uint64{"sf": 1, "max_num_sf": uint64(m.SFGeometry().Count), "log_max_sf": uint64(bits.Len16(m.SFGeometry().Count)), "sf_base_id": SFBaseID, "log_min_sf_size": uint64(m.SFGeometry().LogSizeKiB - 2), "vhca_state": 1, "event_on_vhca_state_allocated": 1, "event_on_vhca_state_active": 1, "event_on_vhca_state_in_use": 1, "event_on_vhca_state_teardown_request": 1} {
			set(caps[:], "cmd_hca_cap", name, value)
		}
		for name, kind := range map[string]uint16{"log_max_tir": 0x900, "log_max_rqt": 0x916, "log_max_cq": 0x400, "log_max_rq": 0x908, "log_max_sq": 0x904} {
			set(caps[:], "cmd_hca_cap", name, uint64(bits.Len32(m.objectLimit(kind))-1))
		}
	}
	if m.embedded {
		set(caps[:], "cmd_hca_cap", "vhca_id", 2+2*uint64(m.plane))
		if m.eswitchManager {
			if !m.sfSupported {
				set(caps[:], "cmd_hca_cap", "log_max_tir", managerTIRLog)
			}
			for name, value := range map[string]uint64{"hairpin": 1, "log_max_hairpin_queues": hairpinQueueLog, "log_max_hairpin_wq_data_sz": hairpinDataLog, "log_min_hairpin_wq_data_sz": hairpinMinDataLog, "log_max_hairpin_num_packets": hairpinPacketLog} {
				set(caps[:], "cmd_hca_cap", name, value)
			}
			set(caps[:], "cmd_hca_cap", "qos", 1)
			for name, value := range map[string]uint64{"pcam_reg": 1, "qcam_reg": 1, "ets": 1, "max_tc": 8} {
				set(caps[:], "cmd_hca_cap", name, value)
			}
			set(caps[:], "cmd_hca_cap", "general_obj_types", get(caps[:], "cmd_hca_cap", "general_obj_types")|uint64(1)<<meterObjectType)
			set(caps[:], "cmd_hca_cap", "shared_object_to_user_object_allowed", 1)
			set(caps[:], "cmd_hca_cap", "eswitch_manager", 1)
			set(caps[:], "cmd_hca_cap", "vport_group_manager", 1)
		}
		set(caps[:], "cmd_hca_cap", "roce", 0)
		set(caps[:], "cmd_hca_cap", "rc", 0)
	}
	if m.pccReactionPoint && m.sf == nil {
		// The embedded PCC command channel uses the owned local RC backend.
		set(caps[:], "cmd_hca_cap", "rc", 1)
	}
	if m.hostPF() {
		setHostPFObjectCaps(&caps)
	}
	return caps
}

// hostSlotMaximumCaps is what the DPU's eswitch manager reports as its host slot's maximum caps, before the host
// boots. The host PF slot reports the host PF's object limits; a host VF slot keeps the default limits.
func (m *Model) hostSlotMaximumCaps() [256]byte {
	caps := m.hostMaximumCaps()
	if m.remoteVFNumber == 0 {
		setHostPFObjectCaps(&caps)
	}
	return caps
}

var hostPFObjectCaps = map[string]uint16{"log_max_tir": 0x900, "log_max_rqt": 0x916, "log_max_cq": 0x400, "log_max_rq": 0x908, "log_max_sq": 0x904}

func setHostPFObjectCaps(caps *[256]byte) {
	for name, kind := range hostPFObjectCaps {
		limit, _ := hostPFObjectLimit(kind)
		set(caps[:], "cmd_hca_cap", name, uint64(bits.Len32(limit)-1))
	}
}

// hostPF is the host-side PF of a BlueField behind its DPU (ConfigureFunction managed, not embedded): not a VF or
// SF, not the DPU's embedded manager.
func (m *Model) hostPF() bool {
	return m.managedHost && !m.embedded && m.parent == nil && m.sf == nil
}

const managerTIRLog = 8

// Weave isolation/churn needs more than 256 live FDB tables. Match the
// shared mlx5 switch profile's 512-table budget; allocation remains sparse.
const managerFTLog = 9

func (m *Model) objectLimit(kind uint16) uint32 {
	if m.sf != nil && kind == 0x400 {
		return 1 << bits.Len32(1+2*MSIXVectors*4-1)
	}
	if m.sfSupported && m.eswitchManager {
		vports := uint32(m.SFGeometry().Count + m.hostVFMax + 3)
		switch kind {
		case 0x900:
			return 1 << bits.Len32(vports*(12+MSIXVectors)-1)
		case 0x916:
			return 1 << bits.Len32(vports*(2+MSIXVectors)-1)
		case 0x400:
			return 1 << bits.Len32(vports*(1+MSIXVectors*4)-1)
		case 0x904:
			return 1 << bits.Len32(vports*MSIXVectors*3-1)
		case 0x908:
			return 1 << bits.Len32(vports*(1+MSIXVectors)-1)
		}
	}
	if limit, ok := hostPFObjectLimit(kind); ok && m.hostPF() {
		return limit
	}
	if kind == 0x930 && m.embedded && m.eswitchManager {
		return 1 << managerFTLog
	}
	if kind == 0x900 && m.embedded && m.eswitchManager {
		return 1 << managerTIRLog
	}
	return 64
}

// hostPFObjectLimit bounds a BlueField host PF's NIC queues and receive steering.
func hostPFObjectLimit(kind uint16) (uint32, bool) {
	// mlx5e opens one channel per CPU, up to the completion vectors. Each channel has RX, TX, XDP-SQ and two
	// control CQs and four SQs (TX, XDP and two control), plus a drop CQ and RQ for the function; an MTU change
	// opens the replacement set before closing the old one. Receive steering adds a direct and an XSK TIR and RQT
	// per channel to the RSS and PTP ones. Bound it by the vectors, not the CPU count: the default 64 objects
	// stopped a 16-CPU host at CREATE_CQ "no resources". The results stay far below a real BlueField-4's
	// log_max_cq/sq/rq/tir/rqt.
	switch kind {
	case 0x400:
		return 1 << bits.Len32(1+2*MSIXVectors*5-1), true
	case 0x904:
		return 1 << bits.Len32(2*MSIXVectors*4-1), true
	case 0x908:
		return 1 << bits.Len32(1+2*MSIXVectors-1), true
	case 0x900:
		return 1 << bits.Len32(11+1+2*MSIXVectors-1), true
	case 0x916:
		return 1 << bits.Len32(1+1+2*MSIXVectors-1), true
	}
	return 0, false
}

func (m *Model) Close() {
	m.Reset()
	if m.parent != nil && m.sf == nil && m.parent.vfs[m.function-1] == m {
		m.parent.vfs[m.function-1] = nil
		m.parent.publishVFInventory()
	}
}

func (m *Model) validFlowMask(mask []byte) bool {
	return validMatchMask(mask)
}

const sharedSteeringUID uint16 = 0xffff

func (m *Model) general2Caps() [256]byte {
	var caps [256]byte
	if m.pccReactionPoint && m.sf == nil {
		caps[92] |= 0x80 | 6 // At most 64 QPs with internal SEND doorbells.
		caps[128] |= 0x80    // Public hca_caps_2 cqc_create_armed bit1024.
		set(caps[:], "cmd_hca_cap_2", "general_obj_types_127_64", 1<<(dpa.PCCConfigObject-64)|1<<(dpa.UARObject-64))
		set(caps[:], "cmd_hca_cap_2", "max_pcc_cq_table_size", 128)
		// Public DOCA probe-priority query: BE32 at0x2c, bit15.
		// Owned priority queues and PCC_CONFIG option52 implement this path.
		caps[0x2e] |= 0x80
	}
	caps[20] = maxHeaderInsertSize // Bounded IPv4/IPv6 VXLAN, IPv4 Geneve/tagged headers or one Geneve TLV.
	set(caps[:], "cmd_hca_cap_2", "flow_counter_bulk_log_max_alloc", flowCounterMaxLog)
	return caps
}
