// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package queue

import (
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dma"
)

// CopyQueue executes the public FlexIO local-DMA (opcode 0x32, opmod 1)
// single-source/single-destination form. The adapter validates both complete
// owned key ranges before Copy mutates memory. Copy must be all-or-error.
// A completion retry never repeats an already committed copy.
type CopyQueue struct {
	QPN, PD  uint32
	Ring     dma.Ring
	Copy     func(sourceKey uint32, source uint64, destinationKey uint32, destination uint64, length uint32) error
	Complete func(counter uint16, opcode byte) error
	consumer uint32
	copied   bool
}

func (q *CopyQueue) Consumer() uint32 { return q.consumer }
func (q *CopyQueue) Submit(memory dma.Memory, producer uint16) error {
	if q.QPN == 0 || q.QPN > 0xffffff || q.Ring.LogStride != 6 || q.Ring.LogSize > 15 || q.Copy == nil || q.Complete == nil {
		return ErrSend
	}
	n := (uint32(producer) - q.consumer) & 0xffff
	if n > 1<<q.Ring.LogSize {
		return ErrSend
	}
	for ; n > 0; n-- {
		if !q.copied {
			var w [64]byte
			if err := q.Ring.Transfer(memory, uint64(q.consumer)*64, w[:], false); err != nil {
				return err
			}
			if binary.BigEndian.Uint32(w[:]) != 1<<24|uint32(uint16(q.consumer))<<8|0x32 || binary.BigEndian.Uint32(w[4:]) != q.QPN<<8|4 || binary.BigEndian.Uint32(w[8:]) != 8 {
				return ErrSend
			}
			for _, v := range w[12:32] {
				if v != 0 {
					return ErrSend
				}
			}
			length := binary.BigEndian.Uint32(w[32:])
			source := binary.BigEndian.Uint64(w[40:])
			destination := binary.BigEndian.Uint64(w[56:])
			if length == 0 || length > 1<<20 || length != binary.BigEndian.Uint32(w[48:]) || source > ^uint64(0)-uint64(length) || destination > ^uint64(0)-uint64(length) {
				return ErrSend
			}
			if err := q.Copy(binary.BigEndian.Uint32(w[36:]), source, binary.BigEndian.Uint32(w[52:]), destination, length); err != nil {
				return err
			}
			q.copied = true
		}
		if err := q.Complete(uint16(q.consumer), 0x32); err != nil {
			return err
		}
		q.consumer++
		q.copied = false
	}
	return nil
}
