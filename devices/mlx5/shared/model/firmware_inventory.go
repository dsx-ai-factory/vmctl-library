// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	sharedfirmware "github.com/NVIDIA/vmctl/devices/mlx5/shared/firmware"
)

func (m *Model) firmwareInventoryRegister(id uint16, write bool, in, out []byte) bool {
	if !sharedfirmware.HandlesRegister(id) && id != 0x9028 {
		return false
	}
	if len(in) != len(out) || len(in) < 20 {
		m.resourceFailure(out, 3)
		return true
	}
	identity := sharedfirmware.Identity{EncryptedFirmware: m.connectX9, ChipID: 0x224, Ports: 2, PSID: "VMCTL_SOFTWARE", Description: "vmctl " + m.inventoryName() + " software NIC", VersionString: "VMCTL_SOFTWARE"}
	if m.deviceGUID != 0 {
		var guid [8]byte
		binary.BigEndian.PutUint64(guid[:], m.deviceGUID)
		copy(identity.MAC[:], guid[2:])
	} else {
		identity.MAC = m.port.mac
	}
	if fw := m.firmwareIdentity(); fw != nil {
		identity.PSID = fw.psid
		identity.Major = fw.major
		identity.Minor = fw.minor
		identity.Sub = fw.sub
		identity.BuildDate = m.firmwareBuildDate(fw)
	}
	copy(out[16:], in[16:])
	if stored := m.burnedFirmwareIdentity(); stored != nil {
		identity.ComponentSize = stored.size
		if id == 0x9061 && binary.BigEndian.Uint32(in[16:20])&(1<<31) != 0 {
			identity.Major = stored.major
			identity.Minor = stored.minor
			identity.Sub = stored.sub
			identity.BuildDate = m.firmwareBuildDate(stored)
		}
	}
	if m.firmwareControl != nil {
		identity.MaxComponentSize = m.firmwareControl.MaxSize
		if status, handled := m.firmwareControl.Register(id, write, out[16:]); handled {
			switch status {
			case 0:
			case 8:
				m.resourceFailure(out, 5)
			case 6:
				m.resourceFailure(out, 2)
			default:
				m.resourceFailure(out, 3)
			}
			return true
		}
	}
	status, handled := sharedfirmware.NoInBandResetRegister(id, write, out[16:])
	if !handled {
		status, _ = sharedfirmware.InventoryRegister(identity, id, write, out[16:])
	}
	switch status {
	case 0:
	case 6:
		m.resourceFailure(out, 2)
	default:
		m.resourceFailure(out, 3)
	}
	return true
}
