// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

// Package model holds the simulated GPU's guest-visible register block.
package model

import "fmt"

// Register offsets in BAR0. The block is read-only; every other offset reads
// zero. It is the simulator's own layout, not real GPU MMIO.
const (
	RegMagic    = 0x00
	RegABI      = 0x04
	RegGPUIndex = 0x08
)

const (
	// Magic identifies the simulated GPU's register block ("NVG1").
	Magic uint32 = 0x3147564e
	// ABI is the register layout version the guest driver checks.
	ABI uint32 = 1
	// GPUs is the number of GPU functions one GB200 compute tray presents.
	GPUs = 4
)

// Registers is one GPU function's read-only register block.
type Registers struct {
	words [3]uint32
}

// NewRegisters returns the register block for the GPU at index within its tray.
func NewRegisters(index uint32) (*Registers, error) {
	if index >= GPUs {
		return nil, fmt.Errorf("GPU index out of range\n  expected: 0 to %d\n  actual: %d", GPUs-1, index)
	}
	return &Registers{words: [3]uint32{Magic, ABI, index}}, nil
}

// Read returns size little-endian bytes at offset. Bytes outside the block
// read zero, so any aligned or unaligned access is well defined.
func (r *Registers) Read(offset uint64, size uint32) uint64 {
	var value uint64
	for i := uint64(0); i < uint64(size) && i < 8; i++ {
		value |= uint64(r.byteAt(offset+i)) << (8 * i)
	}
	return value
}

func (r *Registers) byteAt(offset uint64) byte {
	word := offset / 4
	if word >= uint64(len(r.words)) {
		return 0
	}
	return byte(r.words[word] >> (8 * (offset % 4)))
}
