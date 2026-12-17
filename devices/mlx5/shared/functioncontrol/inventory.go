// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package functioncontrol

import "encoding/binary"

// Inventory is the host context returned by QUERY_ESW_FUNCTIONS (0x740).
// NumVFs and TotalVFs exclude the host PF. Enabled is the firmware's PF
// enable policy, not an assertion that a host driver or VM is connected.
// Lifecycle, authorization and function-change events belong to the caller.
type Inventory struct {
	Enabled          bool
	NumVFs, TotalVFs uint16
}

// QueryInventory validates and fills the fixed response shared by the BF3 and
// CX9 profiles. supported must only be true for their embedded management role.
// The command dispatcher provides a zeroed response with at least a status byte.
// A successful query returns true so the caller can acknowledge discovery.
func QueryInventory(in, out []byte, supported bool, inventory Inventory) bool {
	if len(in) != 16 {
		out[0] = 0x50
		return false
	}
	if len(out) < 128 {
		out[0] = 0x51
		return false
	}
	if !supported {
		out[0] = 2
		return false
	}
	for _, b := range in[6:] {
		if b != 0 {
			out[0] = 3
			return false
		}
	}
	binary.BigEndian.PutUint16(out[18:], inventory.NumVFs)
	binary.BigEndian.PutUint16(out[20:], inventory.TotalVFs)
	if !inventory.Enabled {
		out[17] |= 1
	}
	return true
}
