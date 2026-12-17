// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package ethernet

import wire "github.com/NVIDIA/vmctl/devices/mlx5/shared/protocol"

// Resolve fixed parser fields once; packet processing does not hash field names.
var (
	parserMiscGreProtocol          = wire.Lookup("fte_match_set_misc", "gre_protocol")
	parserMiscGreKPresent          = wire.Lookup("fte_match_set_misc", "gre_k_present")
	parserMiscGreKey               = wire.Lookup("fte_match_set_misc", "gre_key")
	parserL2CvlanTag               = wire.Lookup("fte_match_set_lyr_2_4", "cvlan_tag")
	parserL2Dmac150                = wire.Lookup("fte_match_set_lyr_2_4", "dmac_15_0")
	parserL2Dmac4716               = wire.Lookup("fte_match_set_lyr_2_4", "dmac_47_16")
	parserL2Ethertype              = wire.Lookup("fte_match_set_lyr_2_4", "ethertype")
	parserL2FirstCfi               = wire.Lookup("fte_match_set_lyr_2_4", "first_cfi")
	parserL2FirstPrio              = wire.Lookup("fte_match_set_lyr_2_4", "first_prio")
	parserL2FirstVid               = wire.Lookup("fte_match_set_lyr_2_4", "first_vid")
	parserL2Frag                   = wire.Lookup("fte_match_set_lyr_2_4", "frag")
	parserL2IpDscp                 = wire.Lookup("fte_match_set_lyr_2_4", "ip_dscp")
	parserL2IpEcn                  = wire.Lookup("fte_match_set_lyr_2_4", "ip_ecn")
	parserL2IpProtocol             = wire.Lookup("fte_match_set_lyr_2_4", "ip_protocol")
	parserL2IpVersion              = wire.Lookup("fte_match_set_lyr_2_4", "ip_version")
	parserL2Smac150                = wire.Lookup("fte_match_set_lyr_2_4", "smac_15_0")
	parserL2Smac4716               = wire.Lookup("fte_match_set_lyr_2_4", "smac_47_16")
	parserL2SvlanTag               = wire.Lookup("fte_match_set_lyr_2_4", "svlan_tag")
	parserL2TcpDport               = wire.Lookup("fte_match_set_lyr_2_4", "tcp_dport")
	parserL2TcpFlags               = wire.Lookup("fte_match_set_lyr_2_4", "tcp_flags")
	parserL2TcpSport               = wire.Lookup("fte_match_set_lyr_2_4", "tcp_sport")
	parserL2TtlHoplimit            = wire.Lookup("fte_match_set_lyr_2_4", "ttl_hoplimit")
	parserL2UdpDport               = wire.Lookup("fte_match_set_lyr_2_4", "udp_dport")
	parserL2UdpSport               = wire.Lookup("fte_match_set_lyr_2_4", "udp_sport")
	parserMiscInnerEspSpi          = wire.Lookup("fte_match_set_misc", "inner_esp_spi")
	parserMiscOuterEspSpi          = wire.Lookup("fte_match_set_misc", "outer_esp_spi")
	parserMiscVxlanVni             = wire.Lookup("fte_match_set_misc", "vxlan_vni")
	parserMisc3IcmpCode            = wire.Lookup("fte_match_set_misc3", "icmp_code")
	parserMisc3IcmpType            = wire.Lookup("fte_match_set_misc3", "icmp_type")
	parserMisc3Icmpv6Code          = wire.Lookup("fte_match_set_misc3", "icmpv6_code")
	parserMisc3Icmpv6Type          = wire.Lookup("fte_match_set_misc3", "icmpv6_type")
	parserMisc3OuterTcpSeqNum      = wire.Lookup("fte_match_set_misc3", "outer_tcp_seq_num")
	rssSelectorL3ProtType          = wire.Lookup("rx_hash_field_select", "l3_prot_type")
	rssSelectorL4ProtType          = wire.Lookup("rx_hash_field_select", "l4_prot_type")
	rssSelectorSelectedFields      = wire.Lookup("rx_hash_field_select", "selected_fields")
	rssTirRxHashFieldSelectorInner = wire.Lookup("tirc", "rx_hash_field_selector_inner")
	rssTirRxHashFieldSelectorOuter = wire.Lookup("tirc", "rx_hash_field_selector_outer")
	rssTirRxHashToeplitzKey        = wire.Lookup("tirc", "rx_hash_toeplitz_key")
	rssTirTunneledOffloadEn        = wire.Lookup("tirc", "tunneled_offload_en")
)
