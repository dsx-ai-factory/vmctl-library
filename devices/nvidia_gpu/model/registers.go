// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

// Package model holds the simulated GPU's identity and its guest-visible
// register block.
package model

import "encoding/binary"

// Register offsets in BAR0. The block is read-only; every other offset reads
// zero. It is the simulator's own layout, not real GPU MMIO. Integers are
// little-endian 32-bit words; strings are ASCII, NUL-padded to their field.
// The identity block, 0x00 to 0x5f, is fixed; the fabric block, 0x60 to
// 0x7f, changes as the switch tells the GPU its fabric state; the health
// block, 0x80 to 0x87, changes as a fault is injected or cleared.
//
// Blocks after the fabric block are additions within one ABI: each has a
// bit in RegFeatures, which was a reserved word that reads zero on a device
// without them. A guest reads an added block only when its bit is set.
const (
	RegMagic      = 0x00
	RegABI        = 0x04
	RegGPUIndex   = 0x08
	RegModuleID   = 0x0c
	RegSlotNumber = 0x10
	RegTrayIndex  = 0x14
	RegHostID     = 0x18
	// RegFeatures has one bit for each block added after the fabric block.
	RegFeatures      = 0x1c
	RegUUID          = 0x20
	RegChassisSerial = 0x50
	identityBlock    = 0x60

	// RegFabricState is NVML's fabric state, 1 not started to 3 completed.
	RegFabricState = 0x60
	RegCliqueID    = 0x64
	// RegFabricGeneration counts fabric changes; read it last and again
	// after the other fabric registers to read them consistently.
	RegFabricGeneration = 0x68
	// RegClusterUUID is the NVLink domain UUID, 16 bytes in network order.
	RegClusterUUID = 0x70

	// RegHealth is HealthOK or HealthFailed (FAULT.md). The health block is
	// present when RegFeatures has FeatureHealth.
	RegHealth = 0x80
	// RegHealthGeneration counts health changes.
	RegHealthGeneration = 0x84
	registerBlock       = 0x88
)

// UUIDField is the width of the UUID string field, which keeps a NUL.
const UUIDField = RegChassisSerial - RegUUID

const (
	// Magic identifies the simulated GPU's register block ("NVG1").
	Magic uint32 = 0x3147564e
	// ABI is the register layout version the guest driver checks.
	ABI uint32 = 3
	// FeatureHealth is the RegFeatures bit of the health block.
	FeatureHealth uint32 = 1 << 0
	// GPUs is the number of GPU functions one GB200 compute tray presents.
	GPUs = 4
)

// Registers is one GPU function's read-only register block.
type Registers struct {
	identity [identityBlock]byte
	fabric   *Fabric
	health   *Health
}

// NewRegisters returns the register block of the GPU at index in tray,
// reporting fabric's state and health's fault state.
func NewRegisters(tray Tray, index uint32, fabric *Fabric, health *Health) (*Registers, error) {
	if err := tray.Validate(); err != nil {
		return nil, err
	}
	gpu, err := tray.GPU(index)
	if err != nil {
		return nil, err
	}
	r := &Registers{fabric: fabric, health: health}
	for offset, value := range map[int]uint32{
		RegMagic:      Magic,
		RegABI:        ABI,
		RegGPUIndex:   gpu.Index,
		RegModuleID:   uint32(gpu.ModuleID),
		RegSlotNumber: uint32(tray.SlotNumber),
		RegTrayIndex:  uint32(tray.TrayIndex),
		RegHostID:     uint32(tray.HostID),
		RegFeatures:   FeatureHealth,
	} {
		binary.LittleEndian.PutUint32(r.identity[offset:], value)
	}
	copy(r.identity[RegUUID:RegUUID+UUIDField-1], gpu.UUID)
	copy(r.identity[RegChassisSerial:identityBlock-1], tray.ChassisSerial)
	return r, nil
}

// Read returns size little-endian bytes at offset. Bytes outside the block
// read zero, so any aligned or unaligned access is well defined.
func (r *Registers) Read(offset uint64, size uint32) uint64 {
	var block [registerBlock]byte
	copy(block[:], r.identity[:])
	info, generation := r.fabric.Snapshot()
	binary.LittleEndian.PutUint32(block[RegFabricState:], uint32(info.State))
	binary.LittleEndian.PutUint32(block[RegCliqueID:], info.CliqueID)
	binary.LittleEndian.PutUint32(block[RegFabricGeneration:], generation)
	copy(block[RegClusterUUID:], info.ClusterUUID[:])
	state, healthGeneration := r.health.Snapshot()
	binary.LittleEndian.PutUint32(block[RegHealth:], state)
	binary.LittleEndian.PutUint32(block[RegHealthGeneration:], healthGeneration)
	var value uint64
	for i := uint64(0); i < uint64(size) && i < 8; i++ {
		if at := offset + i; at < registerBlock {
			value |= uint64(block[at]) << (8 * i)
		}
	}
	return value
}
