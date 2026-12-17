// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package hws

// Resolve fixed parser fields once; packet processing does not hash field names.
var (
	parserMiscGreProtocol     = field("fte_match_set_misc", "gre_protocol")
	parserMiscGreKPresent     = field("fte_match_set_misc", "gre_k_present")
	parserMiscGreKey          = field("fte_match_set_misc", "gre_key")
	parserL2FirstVid          = field("fte_match_set_lyr_2_4", "first_vid")
	parserL2FirstCfi          = field("fte_match_set_lyr_2_4", "first_cfi")
	parserL2FirstPrio         = field("fte_match_set_lyr_2_4", "first_prio")
	parserL2CvlanTag          = field("fte_match_set_lyr_2_4", "cvlan_tag")
	parserL2Dmac150           = field("fte_match_set_lyr_2_4", "dmac_15_0")
	parserL2Dmac4716          = field("fte_match_set_lyr_2_4", "dmac_47_16")
	parserL2Ethertype         = field("fte_match_set_lyr_2_4", "ethertype")
	parserL2Frag              = field("fte_match_set_lyr_2_4", "frag")
	parserL2IpDscp            = field("fte_match_set_lyr_2_4", "ip_dscp")
	parserL2IpEcn             = field("fte_match_set_lyr_2_4", "ip_ecn")
	parserL2IpProtocol        = field("fte_match_set_lyr_2_4", "ip_protocol")
	parserL2IpVersion         = field("fte_match_set_lyr_2_4", "ip_version")
	parserL2Smac150           = field("fte_match_set_lyr_2_4", "smac_15_0")
	parserL2Smac4716          = field("fte_match_set_lyr_2_4", "smac_47_16")
	parserL2SvlanTag          = field("fte_match_set_lyr_2_4", "svlan_tag")
	parserL2TcpSport          = field("fte_match_set_lyr_2_4", "tcp_sport")
	parserL2TcpDport          = field("fte_match_set_lyr_2_4", "tcp_dport")
	parserL2TcpFlags          = field("fte_match_set_lyr_2_4", "tcp_flags")
	parserL2TtlHoplimit       = field("fte_match_set_lyr_2_4", "ttl_hoplimit")
	parserMiscInnerEspSpi     = field("fte_match_set_misc", "inner_esp_spi")
	parserMiscOuterEspSpi     = field("fte_match_set_misc", "outer_esp_spi")
	parserMiscSourcePort      = field("fte_match_set_misc", "source_port")
	parserMiscVxlanVni        = field("fte_match_set_misc", "vxlan_vni")
	parserMisc3IcmpCode       = field("fte_match_set_misc3", "icmp_code")
	parserMisc3IcmpType       = field("fte_match_set_misc3", "icmp_type")
	parserMisc3Icmpv6Code     = field("fte_match_set_misc3", "icmpv6_code")
	parserMisc3Icmpv6Type     = field("fte_match_set_misc3", "icmpv6_type")
	parserMisc3OuterTcpSeqNum = field("fte_match_set_misc3", "outer_tcp_seq_num")
)

var parserRefreshMisc3 = [...]wireField{parserMisc3OuterTcpSeqNum, parserMisc3IcmpType, parserMisc3IcmpCode, parserMisc3Icmpv6Type, parserMisc3Icmpv6Code}

func vlanTCI(match []byte) uint16 {
	return uint16(getField(match, parserL2FirstPrio)<<13 | getField(match, parserL2FirstCfi)<<12 | getField(match, parserL2FirstVid))
}
