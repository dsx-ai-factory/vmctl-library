// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

func isSteeringObject(kind uint16) bool { return hwsLeafType(kind) }
func (m *Model) hwsDirectionSupported(direction byte) bool {
	return direction == 0 || direction == 1 || m.embedded && m.eswitchManager && (direction == 0xa || direction == 0xb || direction == 0xc)
}
func (m *Model) managerVport() uint16 {
	if m.embedded {
		return managerVport
	}
	return hostVport
}
func (m *Model) switchVportExists(port uint16) bool {
	if !m.embedded || !m.eswitchManager {
		return false
	}
	return m.managedPortExists(port)
}

// Overlay only capabilities backed by BF4's packet and command adapters.
// Cross-VHCA objects and SFs stay absent. Hairpin and ASO policing are manager-only.
func (m *Model) hwsFlowCaps(group uint16, out []byte) {
	registers := func(properties []byte) {
		for _, part := range []string{"ft_field_support", "ft_field_bitmask_support"} {
			for _, reg := range []string{"metadata_reg_c_0", "metadata_reg_c_1", "metadata_reg_c_2", "metadata_reg_c_3", "metadata_reg_c_4", "metadata_reg_c_5", "metadata_reg_c_6", "metadata_reg_c_7"} {
				set(section(properties, "flow_table_prop_layout", part), "flow_table_fields_supported", reg, 1)
			}
		}
	}
	switch group {
	case 12:
		if m.embedded && m.eswitchManager {
			out[19] |= 0x20
		}
	case 7:
		out[16+0x20f] |= 0xfc
		out[16+0x38f] |= 0xfc
		rx := section(out[16:], "flow_table_nic_cap", "flow_table_properties_nic_receive")
		registers(rx)
		set(rx, "flow_table_prop_layout", "max_modify_header_actions", 8)
		set(rx, "flow_table_prop_layout", "log_max_modify_header_context", m.resourceLog("max_modify_headers", modifyHeaderLimit))
		set(rx, "flow_table_prop_layout", "log_max_ft_num", m.flowTableCountLog(0))
		set(rx, "flow_table_prop_layout", "reparse", 1)
		set(rx, "flow_table_prop_layout", "ignore_flow_level_rtc_valid", 1)
		tx := out[272:336]
		registers(tx)
		set(tx, "flow_table_prop_layout", "max_modify_header_actions", 8)
		set(tx, "flow_table_prop_layout", "log_max_modify_header_context", m.resourceLog("max_modify_headers", modifyHeaderLimit))
		for name, value := range map[string]uint64{"ft_support": 1, "flow_modify_en": 1, "modify_root": 1, "identified_miss_table_mode": 1, "flow_table_modify": 1, "reset_root_to_default": 1, "log_max_ft_size": 16, "max_ft_level": 128, "log_max_ft_num": m.flowTableCountLog(1), "log_max_flow": 12, "flow_counter": 1, "reparse": 1, "ignore_flow_level_rtc_valid": 1} {
			set(tx, "flow_table_prop_layout", name, value)
		}
	case 8:
		if m.embedded && m.eswitchManager {
			registers(out[80:144])
			set(out[80:144], "flow_table_prop_layout", "log_max_destination", 4)
			set(out[80:144], "flow_table_prop_layout", "log_max_ft_num", m.flowTableCountLog(4))
			out[16+0x10f] |= 0xfc
			set(out[80:144], "flow_table_prop_layout", "max_modify_header_actions", 8)
			set(out[80:144], "flow_table_prop_layout", "log_max_modify_header_context", m.resourceLog("max_modify_headers", modifyHeaderLimit))
			set(out[80:144], "flow_table_prop_layout", "reparse", 1)
			set(out[80:144], "flow_table_prop_layout", "ignore_flow_level_rtc_valid", 1)
		}
	}
	if group == 7 {
		m.applyFlowResourceCaps(section(out[16:], "flow_table_nic_cap", "flow_table_properties_nic_receive"), 0)
		m.applyFlowResourceCaps(out[272:336], 1)
	} else if group == 8 && m.embedded && m.eswitchManager {
		m.applyFlowResourceCaps(out[80:144], 4)
	}
}

func (m *Model) managedPortExists(port uint16) bool {
	if m.embedded && port > 0 && port <= m.remoteVFCount {
		return true
	}
	if managedDestination(uint32(port)) {
		return true
	}
	sf := m.sfFor(port)
	return sf != nil && sf.model != nil && sf.Value != sfInvalid
}
