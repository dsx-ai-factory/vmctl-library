// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
// Package virtualfunction supplies the PF/VF lifecycle checks shared by models.
// Callers retain children, DMA, resource maps, identity and packet ownership.
package virtualfunction

func ControlStatus(function, limit uint16, initialized, current, desired, attached bool) byte {
	if function == 0 || function > limit {
		return 3
	}
	if !initialized || current == desired {
		return 4
	}
	if !desired && attached {
		return 6
	}
	return 0
}
func CanOpen(index, limit uint16, enabled, attached bool) bool {
	return index < limit && enabled && !attached
}
