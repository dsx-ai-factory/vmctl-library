// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package model

// Resolve fixed fields once. The packet path uses offsets and widths directly.
var (
	hcaLogUARPageSize                 = field("cmd_hca_cap", "log_uar_page_sz")
	hcaVhcaId                         = field("cmd_hca_cap", "vhca_id")
	cqcCEqnOrApuElement               = field32("cqc", "c_eqn_or_apu_element")
	cqcOi                             = field("cqc", "oi")
	cqcUarPage                        = field("cqc", "uar_page")
	flowTableTableMissAction          = field("flow_table_context", "table_miss_action")
	flowTableTableMissId              = field32("flow_table_context", "table_miss_id")
	matchL2CvlanTag                   = field("fte_match_set_lyr_2_4", "cvlan_tag")
	matchL2Dmac150                    = field("fte_match_set_lyr_2_4", "dmac_15_0")
	matchL2Dmac4716                   = field("fte_match_set_lyr_2_4", "dmac_47_16")
	matchL2Ethertype                  = field("fte_match_set_lyr_2_4", "ethertype")
	matchL2Frag                       = field("fte_match_set_lyr_2_4", "frag")
	matchL2IpDscp                     = field("fte_match_set_lyr_2_4", "ip_dscp")
	matchL2IpEcn                      = field("fte_match_set_lyr_2_4", "ip_ecn")
	matchL2IpProtocol                 = field("fte_match_set_lyr_2_4", "ip_protocol")
	matchL2IpVersion                  = field("fte_match_set_lyr_2_4", "ip_version")
	matchL2Smac150                    = field("fte_match_set_lyr_2_4", "smac_15_0")
	matchL2Smac4716                   = field("fte_match_set_lyr_2_4", "smac_47_16")
	matchL2SvlanTag                   = field("fte_match_set_lyr_2_4", "svlan_tag")
	matchL2TtlHoplimit                = field("fte_match_set_lyr_2_4", "ttl_hoplimit")
	matchMiscInnerEspSpi              = field("fte_match_set_misc", "inner_esp_spi")
	matchMiscOuterEspSpi              = field("fte_match_set_misc", "outer_esp_spi")
	matchMiscSourceEswitchOwnerVhcaId = field("fte_match_set_misc", "source_eswitch_owner_vhca_id")
	matchMiscSourcePort               = field("fte_match_set_misc", "source_port")
	matchMiscSourceSqn                = field("fte_match_set_misc", "source_sqn")
	matchMiscVxlanVni                 = field("fte_match_set_misc", "vxlan_vni")
	matchMisc3IcmpCode                = field("fte_match_set_misc3", "icmp_code")
	matchMisc3IcmpType                = field("fte_match_set_misc3", "icmp_type")
	matchMisc3Icmpv6Code              = field("fte_match_set_misc3", "icmpv6_code")
	matchMisc3Icmpv6Type              = field("fte_match_set_misc3", "icmpv6_type")
	mkcA                              = field("mkc", "a")
	mkcRr                             = field("mkc", "rr")
	mkcRw                             = field("mkc", "rw")
	mkcAccessMode10                   = field("mkc", "access_mode_1_0")
	mkcFree                           = field("mkc", "free")
	mkcLen                            = field("mkc", "len")
	mkcLogPageSize                    = field("mkc", "log_page_size")
	mkcLr                             = field("mkc", "lr")
	mkcLw                             = field("mkc", "lw")
	mkcMkey70                         = field("mkc", "mkey_7_0")
	mkcPd                             = field("mkc", "pd")
	mkcStartAddr                      = field("mkc", "start_addr")
	rqcCounterSetId                   = field("rqc", "counter_set_id")
	rqcHairpinPeerSq                  = field32("rqc", "hairpin_peer_sq")
	rqcState                          = field("rqc", "state")
	rqtcRqtActualSize                 = field("rqtc", "rqt_actual_size")
	sqcHairpinPeerRq                  = field32("sqc", "hairpin_peer_rq")
	tircDispType                      = field("tirc", "disp_type")
	tircIndirectTable                 = field32("tirc", "indirect_table")
	tircInlineRqn                     = field32("tirc", "inline_rqn")
	wqLogHairpinDataSz                = field("wq", "log_hairpin_data_sz")
	wqLogHairpinNumPackets            = field("wq", "log_hairpin_num_packets")
	wqUarPage                         = field("wq", "uar_page")
	refreshMisc3                      = [...]wireField{
		field("fte_match_set_misc3", "outer_tcp_seq_num"),
		field("fte_match_set_misc3", "icmp_type"),
		field("fte_match_set_misc3", "icmp_code"),
		field("fte_match_set_misc3", "icmpv6_type"),
		field("fte_match_set_misc3", "icmpv6_code"),
	}
)
