// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

const ingressMetadataLimit = 64

func (m *Model) ingressMatch(source uint16, sqn uint32, frame []byte) ([512]byte, bool, error) {
	return m.ingressMatchMetadata(source, sqn, frame, nil)
}

func (m *Model) ingressMatchMetadata(source uint16, sqn uint32, frame []byte, metadata *[32]byte) ([512]byte, bool, error) {
	match := packetMatch(frame)
	if metadata != nil {
		copy(match[208:240], metadata[:])
	}
	set(match[64:], "fte_match_set_misc", "source_port", uint64(source))
	set(match[64:], "fte_match_set_misc", "source_sqn", uint64(sqn))
	if m.embedded {
		set(match[64:], "fte_match_set_misc", "source_eswitch_owner_vhca_id", get(m.caps[:], "cmd_hca_cap", "vhca_id"))
	}
	root := m.ingressRoots[source]
	if root == 0 {
		return match, true, nil
	}
	hit, match, end, err := m.walkPacketFlowResult(root, match, nil, nil)
	return match, err == nil && (end == flowMiss || end == flowHit && hit.action&1 != 0), err
}
