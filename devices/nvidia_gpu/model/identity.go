// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"crypto/sha256"
	"fmt"
	"hash/fnv"
	"strconv"
)

// Tray parameters. Each names a device parameter; the device rejects values
// it cannot represent.
const (
	ParamChassisSerial = "chassis_serial"
	ParamSlotNumber    = "slot_number"
	ParamTrayIndex     = "tray_index"
	ParamHostID        = "host_id"
)

// Defaults for a tray without parameters. The chassis serial is as long as a
// real one, so nvidia-smi reports it whole.
const (
	DefaultChassisSerial = "NVSIMCHASSIS0"
	DefaultSlotNumber    = 1
	DefaultTrayIndex     = 0
	DefaultHostID        = 1
)

// ChassisSerialMax is the longest chassis serial nvidia-smi reports. NVML on
// Blackwell fills only the first 13 bytes of platform info's 16-byte chassis
// serial, the length of a real rack serial such as 1822725100200; nvidia-smi
// renders a longer serial cut to 13 characters, which NICo would then fail to
// match against the NVLink switch's inventory.
const ChassisSerialMax = 13

// Tray is a compute tray's place in its rack, as NVML platform info and the
// NVLink switch's compute node inventory report it.
type Tray struct {
	ChassisSerial string
	SlotNumber    uint8
	TrayIndex     uint8
	HostID        uint8
}

// GPU is one GPU's identity within its tray.
type GPU struct {
	Index    uint32
	ModuleID uint8
	UUID     string
	// FabricGUID is the GUID nvidia-smi reports as platform.gpu_fabric_guid
	// and the NVLink switch reports as the GPU's uid.
	FabricGUID uint64
}

// ParseTray reads a tray's identity from device parameters, applying the
// defaults for parameters that are absent.
func ParseTray(parameter func(string) (string, bool)) (Tray, error) {
	tray := Tray{
		ChassisSerial: DefaultChassisSerial,
		SlotNumber:    DefaultSlotNumber,
		TrayIndex:     DefaultTrayIndex,
		HostID:        DefaultHostID,
	}
	if value, ok := parameter(ParamChassisSerial); ok {
		tray.ChassisSerial = value
	}
	for _, field := range []struct {
		name string
		dst  *uint8
	}{
		{ParamSlotNumber, &tray.SlotNumber},
		{ParamTrayIndex, &tray.TrayIndex},
		{ParamHostID, &tray.HostID},
	} {
		value, ok := parameter(field.name)
		if !ok {
			continue
		}
		parsed, err := strconv.ParseUint(value, 10, 8)
		if err != nil {
			return Tray{}, fmt.Errorf("invalid GPU tray parameter\n  parameter: %s\n  expected: an integer from 0 to 255\n  actual: %q", field.name, value)
		}
		*field.dst = uint8(parsed)
	}
	if err := tray.Validate(); err != nil {
		return Tray{}, err
	}
	return tray, nil
}

// Validate checks that platform info can carry the tray's chassis serial.
func (t Tray) Validate() error {
	if len(t.ChassisSerial) == 0 || len(t.ChassisSerial) > ChassisSerialMax {
		return fmt.Errorf("invalid GPU tray parameter\n  parameter: %s\n  expected: 1 to %d characters\n  actual: %q", ParamChassisSerial, ChassisSerialMax, t.ChassisSerial)
	}
	for _, c := range []byte(t.ChassisSerial) {
		if c < 0x21 || c > 0x7e {
			return fmt.Errorf("invalid GPU tray parameter\n  parameter: %s\n  expected: printable ASCII without spaces\n  actual: %q", ParamChassisSerial, t.ChassisSerial)
		}
	}
	return nil
}

// GPU returns the identity of the GPU at index. Module IDs start at 1, as
// NVML reports them. The UUID is derived from the tray's place in its rack,
// so GPUs are distinct across trays and stable across restarts.
func (t Tray) GPU(index uint32) (GPU, error) {
	if index >= GPUs {
		return GPU{}, fmt.Errorf("GPU index out of range\n  expected: 0 to %d\n  actual: %d", GPUs-1, index)
	}
	sum := sha256.Sum256(fmt.Appendf(nil, "vmctl nvidia_gpu\x00%s\x00%d\x00%d\x00%d\x00%d",
		t.ChassisSerial, t.SlotNumber, t.TrayIndex, t.HostID, index))
	uuid := fmt.Sprintf("GPU-%x-%x-%x-%x-%x", sum[0:4], sum[4:6], sum[6:8], sum[8:10], sum[10:16])
	return GPU{Index: index, ModuleID: uint8(index + 1), UUID: uuid, FabricGUID: FabricGUID(uuid)}, nil
}

// FabricGUID is the fabric GUID of the GPU with uuid. Grace-Blackwell reports
// its PDI there, and the guest's mock NVML derives the PDI as the FNV-64a hash
// of the UUID.
func FabricGUID(uuid string) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(uuid)) // hash.Hash.Write never returns an error
	return h.Sum64()
}
