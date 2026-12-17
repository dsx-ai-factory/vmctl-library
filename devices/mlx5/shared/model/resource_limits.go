// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package model

import (
	"fmt"
	"maps"
	"math/bits"
	"strconv"

	"github.com/NVIDIA/vmctl/internal/diagnostic"
)

type resourceLimitSpec struct {
	name    string
	maximum uint32
}

// Counts are powers of two because firmware advertises their base-two logs.
// Omitted values retain each function role's existing default geometry.
var resourceLimitSpecs = []resourceLimitSpec{
	{"max_stc", 1 << 20}, {"max_ste", 1 << 24},
	{"max_rtc", 1 << 20}, {"max_definers", 1 << 20},
	{"max_header_modify_patterns", 1 << 20}, {"max_header_modify_arguments", 1 << 24},
	{"max_stc_alloc", 1 << 16}, {"max_ste_alloc", 1 << 20},
	{"max_flow_counters", 1 << 23}, {"max_meters", 1 << 20},
	{"max_umem", 1 << 20}, {"max_modify_headers", 1 << 20},
	{"max_ingress_metadata", 1 << 20}, {"max_q_counters", 128},
	{"max_uctx", 1 << 15}, {"max_pd", 1 << 20},
	{"max_td", 1 << 20}, {"max_xrcd", 1 << 20},
	{"max_uar", BARSize >> 12},
	{"max_mkeys", 1 << 20}, {"max_free_mkeys", 1 << 20},
	{"max_translation_bytes", 1 << 30},
	{"max_cq", 1 << 20}, {"max_tir", 1 << 20},
	{"max_eq", 255},
	{"max_eq_size", 1 << 15}, {"max_cq_size", 1 << 15},
	{"max_wq_size", 1 << 15}, {"max_qp_size", 1 << 15}, {"max_rqt_size", 1 << 12},
	{"max_umem_pages", 1 << 20}, {"max_given_pages", 1 << 24},
	{"max_hairpin_queues", 1 << 20}, {"max_hairpin_bytes", 1 << 24}, {"max_hairpin_packets", 1 << 20},
	{"max_tis", 1 << 20}, {"max_rqt", 1 << 20},
	{"max_rq", 1 << 20}, {"max_sq", 1 << 20}, {"max_qp", 1 << 20},
	{"max_flow_tables", 1 << 20}, {"max_fdb_tables", 1 << 20},
	{"max_flow_table_size", 1 << 24}, {"max_fdb_table_size", 1 << 24},
	{"max_flow_groups", 1 << 20}, {"max_flow_entries", 1 << 20},
}

// ConfigureResourceLimits consumes device params before the guest starts.
// Configuration is immutable across resets and inherited by SFs and VFs.
func (m *Model) ConfigureResourceLimits(parameter func(string) (string, bool)) error {
	if m.enabled || m.initialized || m.parent != nil || m.vfCount != 0 {
		return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "mlx5 resource limits require an uninitialized physical function"}
	}
	values := make(map[string]uint32)
	for _, spec := range resourceLimitSpecs {
		value, present := parameter(spec.name)
		if !present {
			continue
		}
		n, err := strconv.ParseUint(value, 10, 32)
		minimum := uint64(1)
		switch spec.name {
		case "max_eq_size":
			minimum = 2
		case "max_hairpin_bytes":
			minimum = 1 << hairpinMinDataLog
		}
		if err != nil || n < minimum || n > uint64(spec.maximum) || spec.name != "max_eq" && n&(n-1) != 0 {
			expected := fmt.Sprintf("a decimal power of two from %d through %d", minimum, spec.maximum)
			if spec.name == "max_eq" {
				expected = "a decimal integer from 1 through 255"
			}
			return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "invalid mlx5 resource limit", Cause: err, Fields: []diagnostic.Field{
				{Label: "parameter", Value: spec.name}, {Label: "value", Value: value},
				{Label: "expected", Value: expected},
			}}
		}
		values[spec.name] = uint32(n)
	}
	if len(values) == 0 {
		values = nil
	}
	// A free-key pool is a subset of the total key capacity. Check both
	// supported profiles so later enabling PCC cannot invalidate this input.
	for _, defaults := range [][2]uint32{{64, 64}, {512, 256}} {
		total, free := defaults[0], defaults[1]
		if v := values["max_mkeys"]; v != 0 {
			total = v
		}
		if v := values["max_free_mkeys"]; v != 0 {
			free = v
		} else {
			free = min(free, total)
		}
		if free > total {
			return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "mlx5 max_free_mkeys exceeds max_mkeys"}
		}
	}
	m.resourceLimits = values
	m.caps = m.maximumCaps()
	return nil
}

func (m *Model) resourceLimit(name string, fallback uint32) uint32 {
	if n := m.resourceLimits[name]; n != 0 {
		return n
	}
	return fallback
}

func (m *Model) resourceLog(name string, fallback uint32) uint64 {
	return uint64(bits.Len32(m.resourceLimit(name, fallback)) - 1)
}

func (m *Model) steeringCapacity(kind uint16) uint32 {
	switch kind {
	case hwsSTE:
		return m.resourceLimit("max_ste", hwsSTELimit)
	case hwsSTC:
		return m.resourceLimit("max_stc", hwsSTCLimit)
	case hwsRTC:
		return m.resourceLimit("max_rtc", hwsLeafLimit)
	case hwsDefiner:
		return m.resourceLimit("max_definers", hwsLeafLimit)
	default:
		return m.resourceLimit("max_header_modify_patterns", hwsLeafLimit)
	}
}

func (m *Model) steeringAllocationLog(kind uint16) byte {
	name, fallback := "max_ste_alloc", uint32(1<<hwsSTEAllocLog)
	if kind == hwsSTC {
		name, fallback = "max_stc_alloc", 1<<hwsSTCAllocLog
	}
	return byte(bits.Len32(min(m.resourceLimit(name, fallback), m.steeringCapacity(kind))) - 1)
}

func objectLimitName(kind uint16) string {
	switch kind {
	case 0x400:
		return "max_cq"
	case 0x900:
		return "max_tir"
	case 0x904:
		return "max_sq"
	case 0x908:
		return "max_rq"
	case 0x912:
		return "max_tis"
	case 0x916:
		return "max_rqt"
	case 0x930:
		return "max_flow_tables"
	case 0x800:
		return "max_pd"
	case 0x816:
		return "max_td"
	case 0x80e:
		return "max_xrcd"
	case 0x802:
		return "max_uar"
	case 0x500:
		return "max_qp"
	}
	return ""
}

func (m *Model) applyResourceCaps(caps []byte) {
	for field, name := range map[string]string{
		"log_max_eq_sz": "max_eq_size", "log_max_cq_sz": "max_cq_size",
		"log_max_wq_sz": "max_wq_size", "log_max_qp_sz": "max_qp_size",
		"log_max_rqt_size":            "max_rqt_size",
		"log_max_hairpin_queues":      "max_hairpin_queues",
		"log_max_hairpin_wq_data_sz":  "max_hairpin_bytes",
		"log_max_hairpin_num_packets": "max_hairpin_packets",
	} {
		if n := m.resourceLimits[name]; n != 0 {
			set(caps, "cmd_hca_cap", field, uint64(bits.Len32(n)-1))
		}
	}
	set(caps, "cmd_hca_cap", "log_max_eq", uint64(bits.Len32(m.resourceLimit("max_eq", MSIXVectors)-1)))
	for field, kind := range map[string]uint16{
		"log_max_cq": 0x400, "log_max_tir": 0x900, "log_max_tis": 0x912,
		"log_max_rqt": 0x916, "log_max_rq": 0x908, "log_max_sq": 0x904,
		"log_max_qp": 0x500,
	} {
		if m.resourceLimits[objectLimitName(kind)] != 0 {
			set(caps, "cmd_hca_cap", field, uint64(bits.Len32(m.objectLimit(kind))-1))
		}
	}
	for field, name := range map[string]string{
		"log_max_pd": "max_pd", "log_max_transport_domain": "max_td",
		"log_max_xrcd": "max_xrcd", "log_max_uctx": "max_uctx",
	} {
		set(caps, "cmd_hca_cap", field, m.resourceLog(name, 64))
	}
	if m.resourceLimits["max_mkeys"] != 0 {
		set(caps, "cmd_hca_cap", "log_max_mkey", uint64(bits.Len32(m.mkeyBudget().Total)-1))
	}
	count := uint64(m.resourceLimit("max_flow_counters", flowCounterLimit))
	set(caps, "cmd_hca_cap", "max_flow_counter_15_0", count&0xffff)
	set(caps, "cmd_hca_cap", "max_flow_counter_31_16", count>>16)
	set(caps, "cmd_hca_cap", "max_qp_cnt", uint64(m.resourceLimit("max_q_counters", qCounterLimit)))
	set(caps, "cmd_hca_cap", "log_max_num_header_modify_argument", m.resourceLog("max_header_modify_arguments", hwsARGSlots))
	set(caps, "cmd_hca_cap", "log_header_modify_argument_max_alloc", m.resourceLog("max_header_modify_arguments", hwsARGSlots))
}

func (m *Model) applyFlowResourceCaps(properties []byte, kind byte) {
	set(properties, "flow_table_prop_layout", "log_max_ft_size", m.flowTableMaxLogSize(kind))
	set(properties, "flow_table_prop_layout", "log_max_ft_num", m.flowTableCountLog(kind))
	set(properties, "flow_table_prop_layout", "log_max_flow", m.resourceLog("max_flow_entries", 4096))
}

// effectiveResourceLimits resolves omitted settings using the function profile.
// A pre-parameter checkpoint has no override map.
func (m *Model) effectiveResourceLimits() map[string]uint32 {
	keys := m.mkeyBudget()
	limits := map[string]uint32{
		"max_stc": hwsSTCLimit, "max_ste": hwsSTELimit, "max_rtc": hwsLeafLimit,
		"max_definers": hwsLeafLimit, "max_header_modify_patterns": hwsLeafLimit,
		"max_header_modify_arguments": hwsARGSlots,
		"max_flow_counters":           flowCounterLimit,
		"max_meters":                  meterObjectLimit, "max_umem": userMemoryLimit,
		"max_modify_headers": modifyHeaderLimit, "max_ingress_metadata": ingressMetadataLimit,
		"max_q_counters": qCounterLimit, "max_uctx": 64, "max_pd": 64, "max_td": 64,
		"max_xrcd": 64, "max_uar": BARSize >> 12, "max_mkeys": keys.Total, "max_free_mkeys": keys.Free,
		"max_translation_bytes": uint32(keys.TranslationBytes), "max_eq": MSIXVectors,
		"max_eq_size": 1 << 15, "max_cq_size": 1 << 15, "max_umem_pages": 4096,
		"max_given_pages": maxGivenPages, "max_rqt_size": 128, "max_qp": 64,
		"max_hairpin_bytes": 1 << hairpinDataLog, "max_hairpin_packets": 1 << hairpinPacketLog,
		"max_hairpin_queues": 1 << hairpinQueueLog, "max_flow_groups": 64, "max_flow_entries": 4096,
		"max_fdb_tables": 1 << m.flowTableCountLog(4), "max_flow_table_size": 1 << 16,
		"max_fdb_table_size": 1 << 20,
	}
	for _, kind := range []uint16{0x400, 0x900, 0x904, 0x908, 0x912, 0x916, 0x930} {
		limits[objectLimitName(kind)] = m.objectLimit(kind)
	}
	// An omitted WQ/QP size has distinct advertised and transport admission
	// bounds. Preserve that distinction from a single explicit override.
	for name, value := range m.resourceLimits {
		limits[name] = value
	}
	limits["max_stc_alloc"] = 1 << m.steeringAllocationLog(hwsSTC)
	limits["max_ste_alloc"] = 1 << m.steeringAllocationLog(hwsSTE)
	return limits
}

// The restore candidate remains unpublished until all function profiles pass.
func (m *Model) restoreCheckpointLimits(limits map[string]uint32) error {
	if !maps.Equal(m.resourceLimits, limits) {
		saved := m.resourceLimits
		effective := m.effectiveResourceLimits()
		m.resourceLimits = limits
		if !maps.Equal(effective, m.effectiveResourceLimits()) {
			return fmt.Errorf("checkpoint resource limits differ for function %d: saved %v, configured %v", m.function, saved, limits)
		}
	}
	for i := range m.sfs {
		if child := m.sfs[i].model; child != nil {
			if err := child.restoreCheckpointLimits(limits); err != nil {
				return err
			}
		}
	}
	return nil
}
