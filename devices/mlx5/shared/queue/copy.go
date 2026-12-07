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
	QPN, PD       uint32
	Ring          dma.Ring
	Copy          func(sourceKey uint32, source uint64, destinationKey uint32, destination uint64, length uint32) error
	Complete      func(counter uint16, opcode byte) error
	Update        func([]byte) error
	RDMA          func(read bool, localKey uint32, localAddress uint64, remoteKey uint32, remoteAddress uint64, length uint32) error
	pendingBlocks uint32
	pendingOpcode byte
	unsignaled    bool
	consumer      uint32
	copied        bool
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
	for n > 0 {
		if !q.copied {
			var w [64]byte
			if err := q.Ring.Transfer(memory, uint64(q.consumer)*64, w[:], false); err != nil {
				return err
			}
			opcode := w[3]
			if opcode == 0x25 || opcode == 0x08 || opcode == 0x10 {
				blocks, err := q.applyRDMA(memory, w[:], n)
				if err != nil {
					return err
				}
				q.pendingBlocks, q.pendingOpcode, q.unsignaled = blocks, opcode, w[11]&0x0c == 0
				q.copied = true
			} else {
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
				q.pendingBlocks, q.pendingOpcode, q.unsignaled = 1, 0x32, false
			}
		}
		opcode := q.pendingOpcode
		if opcode == 0 {
			opcode = 0x32
		}
		if !q.unsignaled {
			if err := q.Complete(uint16(q.consumer), opcode); err != nil {
				return err
			}
		}
		blocks := q.pendingBlocks
		if blocks == 0 {
			blocks = 1
		}
		if blocks > n {
			return ErrSend
		}
		q.consumer += blocks
		n -= blocks
		q.copied = false
	}
	return nil
}

func (q *CopyQueue) applyRDMA(memory dma.Memory, first []byte, available uint32) (uint32, error) {
	if first[0] != 0 || binary.BigEndian.Uint16(first[1:3]) != uint16(q.consumer) || binary.BigEndian.Uint32(first[4:8])>>8 != q.QPN || first[7]&0xc0 != 0 || first[8] != 0 || first[9] != 0 || first[10] != 0 || first[11]&^byte(0xec) != 0 {
		return 0, ErrSend
	}
	ds := uint32(first[7])
	blocks := (ds + 3) / 4
	if ds == 0 || blocks > available || ds > 63 {
		return 0, ErrSend
	}
	if first[3] == 0x25 {
		if q.Update == nil || ds < 8 {
			return 0, ErrSend
		}
		w := make([]byte, ds*16)
		copy(w, first[:64])
		if err := q.Ring.Transfer(memory, (uint64(q.consumer)+1)*64, w[64:], false); err != nil {
			return 0, err
		}
		if err := q.Update(w); err != nil {
			return 0, err
		}
		return blocks, nil
	}
	if q.RDMA == nil || ds != 3 || binary.BigEndian.Uint32(first[12:16]) != 0 || binary.BigEndian.Uint32(first[28:32]) != 0 {
		return 0, ErrSend
	}
	length := binary.BigEndian.Uint32(first[32:36])
	local, remote := binary.BigEndian.Uint64(first[40:48]), binary.BigEndian.Uint64(first[16:24])
	if length == 0 || length > 1<<20 || local > ^uint64(0)-uint64(length) || remote > ^uint64(0)-uint64(length) {
		return 0, ErrSend
	}
	if err := q.RDMA(first[3] == 0x10, binary.BigEndian.Uint32(first[36:40]), local, binary.BigEndian.Uint32(first[24:28]), remote, length); err != nil {
		return 0, err
	}
	return blocks, nil
}
