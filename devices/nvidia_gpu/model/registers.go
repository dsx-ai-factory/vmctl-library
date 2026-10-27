// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

// Package model holds the simulated GPU's identity and its guest-visible
// register block.
package model

import "encoding/binary"

// Register offsets in BAR0. The block is read-only; every other offset reads
// zero. It is the simulator's own layout, not real GPU MMIO. Integers are
// little-endian 32-bit words; strings are ASCII, NUL-padded to their field.
const (
	RegMagic         = 0x00
	RegABI           = 0x04
	RegGPUIndex      = 0x08
	RegModuleID      = 0x0c
	RegSlotNumber    = 0x10
	RegTrayIndex     = 0x14
	RegHostID        = 0x18
	RegUUID          = 0x20
	RegChassisSerial = 0x50
	registerBlock    = 0x60
)

// UUIDField is the width of the UUID string field, which keeps a NUL.
const UUIDField = RegChassisSerial - RegUUID

const (
	// Magic identifies the simulated GPU's register block ("NVG1").
	Magic uint32 = 0x3147564e
	// ABI is the register layout version the guest driver checks.
	ABI uint32 = 2
	// GPUs is the number of GPU functions one GB200 compute tray presents.
	GPUs = 4
)

// Registers is one GPU function's read-only register block.
type Registers struct {
	block [registerBlock]byte
}

// NewRegisters returns the register block of the GPU at index in tray.
func NewRegisters(tray Tray, index uint32) (*Registers, error) {
	if err := tray.Validate(); err != nil {
		return nil, err
	}
	gpu, err := tray.GPU(index)
	if err != nil {
		return nil, err
	}
	r := &Registers{}
	for offset, value := range map[int]uint32{
		RegMagic:      Magic,
		RegABI:        ABI,
		RegGPUIndex:   gpu.Index,
		RegModuleID:   uint32(gpu.ModuleID),
		RegSlotNumber: uint32(tray.SlotNumber),
		RegTrayIndex:  uint32(tray.TrayIndex),
		RegHostID:     uint32(tray.HostID),
	} {
		binary.LittleEndian.PutUint32(r.block[offset:], value)
	}
	copy(r.block[RegUUID:RegUUID+UUIDField-1], gpu.UUID)
	copy(r.block[RegChassisSerial:registerBlock-1], tray.ChassisSerial)
	return r, nil
}

// Read returns size little-endian bytes at offset. Bytes outside the block
// read zero, so any aligned or unaligned access is well defined.
func (r *Registers) Read(offset uint64, size uint32) uint64 {
	var value uint64
	for i := uint64(0); i < uint64(size) && i < 8; i++ {
		if at := offset + i; at < registerBlock {
			value |= uint64(r.block[at]) << (8 * i)
		}
	}
	return value
}
