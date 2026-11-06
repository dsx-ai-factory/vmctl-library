// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0
package model

import (
	"encoding/binary"
)

const headerInsertSize = 50

type headerInsertEdit struct {
	argument *hwsLeaf
	offset   uint32
}

func (m *Model) validHeaderInsertBinding(uid uint16, aid, offset uint32, pd *uint32) bool {
	arg := m.argLeaf(aid)
	if arg == nil || arg.owner != uid {
		return false
	}
	start := (uint64(aid%arg.count) + uint64(offset)) * 64
	return start+headerInsertSize <= uint64(len(arg.argData)) && (pd == nil || binary.BigEndian.Uint32(arg.context[16:20]) == *pd)
}
