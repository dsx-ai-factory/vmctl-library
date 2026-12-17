// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package nvconfig

// NoOptionROMProfile describes an explicit absence of NIC boot ROM, not an
// executable image or an arbitrary register fallback. IDs/layouts are the MFT
// mlxconfig database's nv_rom_* records. Call only for profiles with no PCI ROM.
func NoOptionROMProfile(kind uint32) (FixedProfile, bool) {
	if kind == 0x101 {
		return FixedProfile{make([]byte, 4), false}, true
	} // nv_rom_cap: no ROM features
	// Only the two physical-function selectors of the single modeled host exist.
	base := kind & ^uint32(1<<10)
	sizes := map[uint32]int{0x03000221: 4, 0x03000195: 4, 0x03000202: 12, 0x03000222: 4, 0x03000196: 4, 0x03000206: 4}
	size, ok := sizes[base]
	if !ok {
		return FixedProfile{}, false
	}
	// All boot protocols, VLAN enables, HII and debug logging are disabled.
	return FixedProfile{make([]byte, size), true}, true
}
func NoOptionROMRegister(allowWrite bool, id uint16, write bool, data []byte) (byte, bool) {
	return FixedRegister(allowWrite, id, write, data, NoOptionROMProfile)
}
