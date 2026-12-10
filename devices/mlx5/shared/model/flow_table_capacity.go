// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

func (m *Model) flowTableMaxLogSize(kind byte) uint64 {
	// Stock bridge groups partition a 2^20-slot FDB address space. Tables are
	// sparse maps; this does not raise the 4096 installed-rule budget.
	if kind == 4 && m.embedded {
		return m.resourceLog("max_fdb_table_size", 1<<20)
	}
	return m.resourceLog("max_flow_table_size", 1<<16)
}

func (m *Model) freeFlowTableID(kind byte) uint32 {
	if kind != 0 && kind != 1 && kind != 2 && kind != 3 && kind != 4 {
		return 0
	}
	limit := uint32(1) << m.flowTableCountLog(kind)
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

	for id := uint32(1); id <= 5*max(m.objectLimit(0x930), m.resourceLimit("max_fdb_tables", 1<<managerFTLog)); id++ {
		if m.tables[id] == nil && !m.resourceRetired(resourceKey{0x930, id}) {
			return id
		}
	}
	return 0
}

// FDB priorities in stock mlx5 place the slow path above level 127. Levels
// are labels, not preallocated tables; retain the existing per-kind budget.
func (m *Model) flowTableLevelLimit(kind byte) uint64 {
	if kind == 4 && m.embedded {
		return 255
	}
	return 128
}

func (m *Model) flowTableCountLog(kind byte) uint64 {
	if m.embedded && m.eswitchManager && kind != 3 {
		if kind == 4 {
			return m.resourceLog("max_fdb_tables", m.resourceLimit("max_flow_tables", 1<<managerFTLog))
		}
		return m.resourceLog("max_flow_tables", 1<<managerFTLog)
	}
	return m.resourceLog("max_flow_tables", 64)
}
