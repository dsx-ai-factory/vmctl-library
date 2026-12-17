// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

// Package queue implements mlx5 queue publication without owning device resources.
package queue

import (
	"errors"

	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dma"
)

// Pending uses the common low 16 consumer bits. CQs are bounded to 2^15 entries.
func Pending(producer, consumer uint32) uint32 { return (producer - consumer) & 0xffff }

// Publish writes the ownership byte last. The caller advances its producer and
// requests interrupts only after success. Scratch must be pointer-free for cgo.
func Publish(memory dma.Memory, ring dma.Ring, producer uint32, scratch []byte) error {
	if len(scratch) != 64 || ring.LogStride < 6 {
		return errors.New("invalid queue entry")
	}
	scratch[63] = scratch[63]&0xf0 | byte((producer>>ring.LogSize)&1)
	offset := (uint64(producer&((1<<ring.LogSize)-1)) << ring.LogStride) + (1 << ring.LogStride) - 64
	if err := ring.Transfer(memory, offset, scratch[:63], true); err != nil {
		return err
	}
	return ring.Transfer(memory, offset+63, scratch[63:], true)
}
