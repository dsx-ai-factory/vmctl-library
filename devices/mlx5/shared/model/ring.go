// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package model

import "github.com/NVIDIA/vmctl/devices/mlx5/shared/dma"

type dmaRing = dma.Ring

var parseRing = dma.ParseRing

func (m *Model) ringTransfer(r dmaRing, offset uint64, data []byte, write bool) error {
	if err := r.Transfer(m.memory, offset, data, write); err != nil {
		return dmaFailure("transfer queue memory", err)
	}
	return nil
}
