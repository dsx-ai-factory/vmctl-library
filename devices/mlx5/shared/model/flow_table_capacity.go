// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0
package model

func (m *Model) flowTableMaxLogSize(kind byte) uint64 {
	// Stock bridge groups partition a 2^20-slot FDB address space. Tables are
	// sparse maps; this does not raise the 4096 installed-rule budget.
	if kind == 4 && m.embedded {
		return 20
	}
	return 16
}

func (m *Model) freeFlowTableID(kind byte) uint32 {
	if kind != 0 && kind != 1 && kind != 3 && kind != 4 && !(kind == 2 && m.multiportDriver) {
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

	for id := uint32(1); id <= 4*m.objectLimit(0x930); id++ {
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
		return managerFTLog
	}
	return 6
}
