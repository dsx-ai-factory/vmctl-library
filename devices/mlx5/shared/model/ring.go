// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: Apache-2.0

package model

import "github.com/nvidia-dev/vmctl/devices/mlx5/shared/dma"

type dmaRing = dma.Ring

var parseRing = dma.ParseRing

func (m *Model) ringTransfer(r dmaRing, offset uint64, data []byte, write bool) error {
	if err := r.Transfer(m.memory, offset, data, write); err != nil {
		return dmaFailure("transfer queue memory", err)
	}
	return nil
}
