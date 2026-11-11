// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0
package model

import (
	"encoding/binary"
	"github.com/nvidia-dev/vmctl/devices/mlx5/shared/hws"
)

const headerInsertSize = hws.HeaderInsertSize
const maxHeaderInsertSize = hws.MaxHeaderInsertSize

type headerInsertEdit struct {
	argument *hwsLeaf
	offset   uint32
	size     uint32
}

func (m *Model) validHeaderInsertBinding(uid uint16, aid, offset, size uint32, pd *uint32) bool {
	arg := m.argLeaf(aid)
	if arg == nil || arg.owner != uid || (size != headerInsertSize && size != maxHeaderInsertSize) {
		return false
	}
	start := (uint64(aid%arg.count) + uint64(offset)) * 64
	return start+uint64(size) <= uint64(len(arg.argData)) && (pd == nil || binary.BigEndian.Uint32(arg.context[16:20]) == *pd)
}
