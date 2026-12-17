// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package firmware

import (
	"encoding/binary"
	"math"
)

// Identity is supplied by the owning model. Strings and numeric versions report
// its actual profile/active selection, never an inferred vendor release.
type Identity struct {
	// EncryptedFirmware identifies the modeled target's image format. Opaque
	// transfers still require catalog validation; this does not claim secure
	// boot, signature verification, decryption, or an active vendor release.
	EncryptedFirmware                bool
	ChipID                           uint32
	Ports                            uint16
	MAC                              [6]byte
	Major, Minor, Sub                uint16
	PSID, Description, VersionString string
	BuildDate                        uint32
	ComponentSize, MaxComponentSize  uint32
}

func HandlesRegister(reg uint16) bool {
	switch reg {
	case 0x9020, 0x902c, 0x907f, 0x9060, 0x9061, 0x9062, 0x9063, 0x9064:
		return true
	}
	return false
}

// InventoryRegister implements the read-only firmware inventory used by flint.
// Wire layouts follow Mellanox/mstflint tools_layouts/reg_access_hca_layouts.
// The boot component reports model/selected metadata; data access and update
// handles remain unsupported. This function never grants flash write authority.
func InventoryRegister(identity Identity, reg uint16, write bool, data []byte) (byte, bool) {
	if !HandlesRegister(reg) {
		return 0, false
	}
	if write {
		return 6, true
	}
	if len(identity.VersionString) > 91 || len(identity.PSID) > 16 || identity.Major > 255 || identity.Minor > 255 {
		return 7, true
	}
	switch reg {
	case 0x9020: // MGIR: real modeled identity and selected metadata.
		if len(data) < 160 || len(data) > 1024 || len(data)%4 != 0 || !allZero(data[160:]) {
			return 7, true
		}
		clear(data)
		binary.BigEndian.PutUint32(data, identity.ChipID)
		binary.BigEndian.PutUint32(data[4:], uint32(identity.Ports)<<16)
		binary.BigEndian.PutUint32(data[8:], identity.ChipID)
		copy(data[18:24], identity.MAC[:])
		data[33], data[34] = byte(identity.Major), byte(identity.Minor)
		binary.BigEndian.PutUint32(data[36:], uint32(identity.Sub))
		copy(data[48:64], identity.PSID)
		binary.BigEndian.PutUint32(data[68:], uint32(identity.Major))
		binary.BigEndian.PutUint32(data[72:], uint32(identity.Minor))
		binary.BigEndian.PutUint32(data[76:], uint32(identity.Sub))
		if identity.EncryptedFirmware {
			data[87] |= 1 << 3 // fw_info encryption: bit 444 from byte 32.
		}

	case 0x902c: // MVTS: no timestamp has been provisioned by this model.
		// GET running/next returns the protocol's empty entry. SET remains
		// unsupported: no rollback protection or writable timestamp is claimed.
		if len(data) != 20 || data[0]&^byte(0x40) != 0 || !allZero(data[1:]) {
			return 7, true
		}
		running := data[0]
		clear(data)
		data[0] = running

	case 0x907f: // MCAM: register availability, not permission to burn firmware.
		if len(data) != 72 {
			return 7, true
		}
		group, features := data[3], data[1]
		clear(data)
		data[3], data[1] = group, features
		if group == 0 {
			// Flint requires all five component registers to select firmware control.
			// MCC reports idle; MCDA rejects data access. No DMA support is advertised.
			binary.BigEndian.PutUint32(data[8:], 0x1f)
			binary.BigEndian.PutUint32(data[16:], 1) // MGIR
		}
		if features == 0 && identity.EncryptedFirmware {
			// NIC MCAM masks use high-to-low dwords: feature 40, MGIR encryption.
			binary.BigEndian.PutUint32(data[48:], 1<<8)
		}
	case 0x9060: // MCQS: one active boot component at index zero.
		if len(data) != 16 || binary.BigEndian.Uint32(data)&0x0fffffff != 0 || data[15] != 0 {
			return 7, true
		}
		clear(data)
		binary.BigEndian.PutUint32(data, 1<<31)    // last index
		binary.BigEndian.PutUint16(data[6:], 1)    // BOOT_IMG
		binary.BigEndian.PutUint32(data[8:], 0x23) // IN_USE / ACTIVE
	case 0x9061: // MCQI: capabilities and version, with bounded partial reads.
		if len(data) < 24 || binary.BigEndian.Uint32(data)&0x7fffffff != 0 || binary.BigEndian.Uint32(data[4:]) != 0 {
			return 7, true
		}
		var info [124]byte
		switch data[11] {
		case 0:
			binary.BigEndian.PutUint32(info[:], 3)
			binary.BigEndian.PutUint32(info[4:], identity.ComponentSize)
			if identity.MaxComponentSize != 0 {
				binary.BigEndian.PutUint32(info[8:], identity.MaxComponentSize)
				info[12] = 2 << 4 // four-byte MCDA word alignment
				binary.BigEndian.PutUint16(info[14:], 128)
			} // capabilities and version only
			// No image bytes, read enable, write size, or update capacity.
		case 1:
			// Software-model release, not a released NVIDIA firmware version.
			// Zero means no selected vendor-image metadata; it must not be
			// replaced with an invented release to satisfy a consumer.
			if identity.BuildDate != 0 {
				info[0] = 0x20
			} // date valid only when supplied
			//                                    // build_time_valid
			info[3] = byte(len(identity.VersionString) + 1)                                                                  // Includes the terminating NUL.
			binary.BigEndian.PutUint32(info[4:], uint32(identity.Major)<<24|uint32(identity.Minor)<<16|uint32(identity.Sub)) // selected/model version
			binary.BigEndian.PutUint32(info[12:], identity.BuildDate)                                                        // BCD date, when supplied
			copy(info[32:], identity.VersionString)
		default:
			return 7, true
		}
		offset := uint64(binary.BigEndian.Uint32(data[16:]))
		size := uint64(binary.BigEndian.Uint16(data[22:]))
		// MFT 4.34 requests 128 bytes in the 124-byte MCQI data union.
		// Bound the actual response by info_size and the supplied buffer.
		if offset > uint64(len(info)) || size > 128 {
			return 7, true
		}
		size = min(size, uint64(len(info))-offset)
		if size > uint64(len(data))-24 {
			return 7, true
		}
		clear(data[24:])
		binary.BigEndian.PutUint32(data[12:], uint32(len(info)))
		copy(data[24:24+size], info[offset:])
	case 0x9062: // MCC: idle, no update handle can be acquired.
		if len(data) != 32 || binary.BigEndian.Uint16(data[6:]) != 0 || binary.BigEndian.Uint32(data[20:]) != 0 {
			return 7, true
		}
		clear(data)
	case 0x9063: // MCDA: there is no downloadable or uploadable flash image.
		return 6, true
	case 0x9064: // MQIS: chunked software identity strings.
		if len(data) < 16 {
			return 7, true
		}
		var value string
		switch data[3] {
		case 1:
			value = identity.PSID
		case 2:
			value = identity.Description
		case 3, 4:
			value = identity.PSID
		default:
			return 7, true
		}
		value += "\x00"
		valueLength := len(value)
		if valueLength > math.MaxUint16 {
			return 7, true
		}
		length := uint16(valueLength)
		offset := binary.BigEndian.Uint16(data[8:])
		size := binary.BigEndian.Uint16(data[10:])
		if offset > length || int(size) > len(data)-16 {
			return 7, true
		}
		size = min(size, length-offset)
		binary.BigEndian.PutUint16(data[6:], length)
		binary.BigEndian.PutUint16(data[10:], size)
		clear(data[16:])
		copy(data[16:], value[offset:offset+size])
	default:
		return 0, false

	}
	return 0, true
}
