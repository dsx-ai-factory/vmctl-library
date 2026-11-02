// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"encoding/binary"
)

func (m *Model) rejectRTCTableCommand(op uint16, in, out []byte) bool {
	create := op == 0x930 && in[26]&0x80 != 0
	binding := op == 0x93c && binary.BigEndian.Uint16(in[14:16])&2 != 0
	if !create && !binding {
		return false
	}

	m.resourceFailure(out, 3)
	return true
}

func (m *Model) validMissGraph(id uint32, candidate *flowTable) bool {
	seen := make(map[uint32]bool)
	for next := id; next != 0; {
		if seen[next] {
			return false
		}
		seen[next] = true
		ft := m.tables[next]
		if next == id {
			ft = candidate
		}
		if ft == nil {
			return false
		}
		next = 0
		if get(ft.context, "flow_table_context", "table_miss_action") == 1 {
			next = get32(ft.context, "flow_table_context", "table_miss_id")
		}
	}
	return true
}
