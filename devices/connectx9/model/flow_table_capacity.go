// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0
package model

func (m *Model) flowTableMaxLogSize(kind byte) uint64 {
	return 16
}

func (m *Model) freeFlowTableID(kind byte) uint32 {
	if kind != 0 && kind != 1 && kind != 3 && kind != 4 {
		return 0
	}
	limit := m.objectLimit(0x930)
	var used uint32
	for _, table := range m.tables {
		if table.kind == kind {
			used++
		}
	}
	for key, life := range m.resourceLife {
		if key.kind == 0x930 && life.retired && life.tableKind == kind {
			used++
		}
	}
	if used >= limit {
		return 0
	}

	for id := uint32(1); id <= 4*limit; id++ {
		if m.tables[id] == nil && !m.resourceRetired(resourceKey{0x930, id}) {
			return id
		}
	}
	return 0
}
