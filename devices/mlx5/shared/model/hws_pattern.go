// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/hws"
)

const hwsPattern = hws.Pattern

// OFED hws/prm.h header_modify_pattern and cmd.c: count at byte32,
// immutable 8-byte operations at byte48. Vendor uses a padded 560-byte input.
// No query layout is documented by these sources; QUERY stays unsupported.
func (m *Model) patternCommand(op, uid uint16, in, out []byte) error {
	id := binary.BigEndian.Uint32(in[8:12])
	if op == 0xa00 {
		if len(in) < 48 || id != 0 || !allZero(in[12:32]) || !allZero(in[33:48]) {
			m.resourceFailure(out, 3)
			return nil
		}
		n := int(in[32])
		end := 48 + n*8
		if n == 0 || n > 64 || (len(in) != end && len(in) != 560) || end > len(in) || !allZero(in[end:]) {
			m.resourceFailure(out, 3)
			return nil
		}
		ops := make([][8]byte, n)
		for i := range ops {
			copy(ops[i][:], in[48+i*8:56+i*8])
			if !validPatternOp(ops[i]) {
				m.resourceFailure(out, 3)
				return nil
			}
		}
		if !validPatternSequence(ops) {
			m.resourceFailure(out, 3)
			return nil
		}
		for id := uint32(1); id <= m.steeringCapacity(hwsPattern); id++ {
			key := resourceKey{hwsPattern, id}
			if m.hwsLeaves[key] == nil {
				m.hwsLeaves[key] = &hwsLeaf{owner: uid, count: 1, pattern: ops}
				binary.BigEndian.PutUint32(out[8:], id)
				return nil
			}
		}
		m.resourceFailure(out, 0xf)
		return nil
	}
	leaf := m.hwsLeaves[resourceKey{hwsPattern, id}]
	if leaf == nil {
		m.resourceFailure(out, 5)
		return nil
	}
	if leaf.owner != uid || len(in) != 16 || !allZero(in[12:]) {
		m.resourceFailure(out, 3)
		return nil
	}
	if op != 0xa03 {
		m.resourceFailure(out, 2)
		return nil
	}
	if m.stcReferences(0x0e, id, 1) {
		m.resourceFailure(out, 6)
		return nil
	}
	delete(m.hwsLeaves, resourceKey{hwsPattern, id})
	return nil
}

func (m *Model) validPatternBinding(uid uint16, pid, aid, offset uint32, pd *uint32) bool {
	pat, arg := m.hwsLeaves[resourceKey{hwsPattern, pid}], m.argLeaf(aid)
	if pat == nil || arg == nil || pat.owner != uid || arg.owner != uid {
		return false
	}
	start := uint64(aid%arg.count) + uint64(offset)
	if start*64+uint64(len(pat.pattern))*8 > uint64(len(arg.argData)) {
		return false
	}
	return pd == nil || binary.BigEndian.Uint32(arg.context[16:20]) == *pd
}
func (m *Model) actionARGReferenced(base, count uint32) bool {
	for key, leaf := range m.hwsLeaves {
		if key.kind != hwsSTC || key.id%leaf.count != 0 {
			continue
		}
		for _, ctx := range leaf.actions {
			id := binary.BigEndian.Uint32(ctx[36:40])
			if (ctx[19] == 0x0e || ctx[19] == 0x0b) && id >= base && id-base < count {
				return true
			}
		}
	}
	return false
}

type patternEdit struct {
	pattern, argument *hwsLeaf
	offset            uint32
}
