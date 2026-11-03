// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: Apache-2.0
package model

import (
	"encoding/binary"
	"github.com/nvidia-dev/vmctl/shared/mlx5/steering"
)

// Ingress metadata contexts are kernel-owned SET-C0 actions only.
type ingressMetadata struct{ action steering.MetadataAction }

const ingressMetadataLimit = 64

func (m *Model) modifyHeaderCommand(op uint16, in, out []byte) error {
	if len(in) < 16 {
		m.resourceFailure(out, 0x50)
		return nil
	}
	if len(out) < 16 {
		m.resourceFailure(out, 0x51)
		return nil
	}
	if !m.initialized {
		m.resourceFailure(out, 4)
		return nil
	}
	if !m.embedded || !allZero(in[2:8]) {
		m.resourceFailure(out, 3)
		return nil
	}
	if op == 0x941 {
		id := binary.BigEndian.Uint32(in[8:12])
		if len(in) != 16 || !allZero(in[12:]) {
			m.resourceFailure(out, 3)
			return nil
		}
		if m.modifyHeaders[id] == nil {
			m.resourceFailure(out, 5)
			return nil
		}
		for _, table := range m.tables {
			for _, entry := range table.entries {
				if entry.modifyHeader == id {
					m.resourceFailure(out, 6)
					return nil
				}
			}
		}
		delete(m.modifyHeaders, id)
		return nil
	}
	if len(in) != 24 || !allZero(in[8:12]) || in[12] != 3 || !allZero(in[13:15]) || in[15] != 1 {
		m.resourceFailure(out, 3)
		return nil
	}
	action, valid := steering.ParseMetadataAction(in[16:])
	if !valid || action.Copy || action.Destination != 236 {
		m.resourceFailure(out, 3)
		return nil
	}
	for id := uint32(1); id <= ingressMetadataLimit; id++ {
		if m.modifyHeaders[id] == nil {
			m.modifyHeaders[id] = &ingressMetadata{action}
			binary.BigEndian.PutUint32(out[8:12], id)
			return nil
		}
	}
	m.resourceFailure(out, 0xf)
	return nil
}

func (m *Model) ingressMatch(source uint16, sqn uint32, frame []byte) ([512]byte, bool, error) {
	match := packetMatch(frame)
	set(match[64:], "fte_match_set_misc", "source_port", uint64(source))
	set(match[64:], "fte_match_set_misc", "source_sqn", uint64(sqn))
	root := m.ingressRoots[source]
	if root == 0 {
		return match, true, nil
	}
	hit, match, end, err := m.walkPacketFlowResult(root, match, nil, nil)
	return match, err == nil && (end == flowMiss || end == flowHit && hit.action&1 != 0), err
}
