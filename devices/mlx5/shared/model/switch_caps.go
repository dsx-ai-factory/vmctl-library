// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

// Read-only discovery of the implemented ECPF subset. General manager flags
// require explicit pre-probe configuration.
func (m *Model) switchCaps(group uint16, in, out []byte) {
	if !m.embedded {
		out[0] = 2
		return
	}
	if len(in) != 16 || !allZero(in[4:6]) || !allZero(in[8:]) {
		out[0] = 3
		return
	}
	clear(out[16:])
	if group == 9 {
		if m.multiportFDB != nil || m.multiportDriver {
			// Released drivers retain this legacy shared-FDB prerequisite even
			// though they use reserved uplink metadata instead of a shared ACL.
			// Upstream removed that stale gate in Linux commit 66b25da0cfed.
			// Keep it scoped to the complete native shared-FDB backend.
			set(out[16:], "e_switch_cap", "esw_shared_ingress_acl", 1)
			set(out[16:], "e_switch_cap", "root_ft_on_other_esw", 1)
			set(out[16:], "e_switch_cap", "merged_eswitch", 1)
		}
		// This ECPF uses the uplink netdev for its own traffic. Do not advertise
		// a separate ECPF representor: the stock reporter path has no devlink port
		// for that vport. The external host PF representor remains discoverable.
		for _, field := range []string{"vport_cvlan_strip", "vport_cvlan_insert_if_not_exist", "esw_functions_changed", "esw_uplink_ingress_acl"} {
			set(out[16:], "e_switch_cap", field, 1)
		}
		return
	}
	set(out[16:], "flow_table_eswitch_cap", "fdb_to_vport_reg_c_id", 1)
	if m.multiportFDB != nil || m.multiportDriver {
		set(out[16:], "flow_table_eswitch_cap", "egress_acl_forward_to_vport", 1)
		egress := section(out[16:], "flow_table_eswitch_cap", "flow_table_properties_esw_acl_egress")
		for name, value := range map[string]uint64{"ft_support": 1, "flow_modify_en": 1, "modify_root": 1, "identified_miss_table_mode": 1, "flow_table_modify": 1, "reset_root_to_default": 1, "log_max_ft_size": 16, "max_ft_level": 128, "log_max_ft_num": 6, "log_max_flow": 12} {
			set(egress, "flow_table_prop_layout", name, value)
		}
		for _, name := range []string{"ft_field_support", "ft_field_bitmask_support"} {
			set(section(egress, "flow_table_prop_layout", name), "flow_table_fields_supported", "source_eswitch_port", 1)
		}
	}

	acl := section(out[16:], "flow_table_eswitch_cap", "flow_table_properties_esw_acl_ingress")
	for name, value := range map[string]uint64{"ft_support": 1, "flow_modify_en": 1, "modify_root": 1, "identified_miss_table_mode": 1, "flow_table_modify": 1, "reset_root_to_default": 1, "log_max_ft_size": 16, "max_ft_level": 128, "log_max_ft_num": 6, "log_max_flow": 12, "log_max_modify_header_context": 6, "max_modify_header_actions": 1} {
		set(acl, "flow_table_prop_layout", name, value)
	}
	for _, sectionName := range []string{"ft_field_support", "ft_field_bitmask_support"} {
		for _, field := range []string{"outer_dmac", "metadata_reg_c_0"} {
			set(section(acl, "flow_table_prop_layout", sectionName), "flow_table_fields_supported", field, 1)
		}
	}
	properties := section(out[16:], "flow_table_eswitch_cap", "flow_table_properties_nic_esw_fdb")
	for name, value := range map[string]uint64{
		"push_vlan": 1, "pop_vlan": 1, "push_vlan_2": 1, "pop_vlan_2": 1, "flow_counter": 1,
		"ft_support": 1, "flow_modify_en": 1, "modify_root": 1,
		"identified_miss_table_mode": 1, "flow_table_modify": 1, "reset_root_to_default": 1,
		"log_max_ft_size": m.flowTableMaxLogSize(4), "max_ft_level": m.flowTableLevelLimit(4), "log_max_ft_num": 6,
		"log_max_destination": 0, "log_max_flow": 12,
	} {
		set(properties, "flow_table_prop_layout", name, value)
	}
	for _, sectionName := range []string{"ft_field_support", "ft_field_bitmask_support"} {
		supported := section(properties, "flow_table_prop_layout", sectionName)
		for _, field := range []string{"outer_dmac", "outer_smac", "outer_ether_type", "outer_ip_version", "outer_first_prio", "outer_first_cfi", "outer_first_vid", "outer_sip", "outer_dip", "outer_frag", "outer_ip_protocol", "outer_ip_ecn", "outer_ip_dscp", "outer_udp_sport", "outer_udp_dport", "outer_tcp_sport", "outer_tcp_dport", "outer_tcp_flags", "source_eswitch_port", "metadata_reg_c_0"} {
			set(supported, "flow_table_fields_supported", field, 1)
		}
	}
}
