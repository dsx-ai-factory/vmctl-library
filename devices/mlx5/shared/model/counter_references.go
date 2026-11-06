// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

func (m *Model) counterReferences(kind uint16, id uint32) bool {
	if kind == 0x800 {
		for _, counter := range m.flowCounters {
			if counter.pd == id {
				return true
			}
		}
	}
	return m.rtcReferences(kind, id)
}
