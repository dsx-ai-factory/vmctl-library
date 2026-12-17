// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/statistics"
	"strconv"
)

func (m *Model) SetStatistics(c *statistics.Collection) {
	m.statistics = c
	name := "pf"
	if m.sf != nil {
		name = "sf/" + strconv.Itoa(int(m.function))
	}
	m.stats = c.Group(name)
}
func (m *Model) postEvent(kind byte, data [32]byte) error { return m.postEventSubtype(kind, 0, data) }
