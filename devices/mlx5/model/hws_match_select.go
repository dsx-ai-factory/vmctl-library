// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import "encoding/binary"

// QueryMatchSelectField implements the public libnvhws query ABI (0xb31).
// IDs 4/5/6 describe passive PLB port/strict/preferred classification metadata.
// Ethernet ingress has no PLB annotation, so these fields start at zero. This
// does not enable adaptive port selection or any metadata-writing action.
// Dynamic parser locations are device-defined: advertise precisely the bytes
// mapped by both selector executors. Match bytes 504..506 are reserved here.
func QueryMatchSelectField(in, out []byte) byte {
	if len(in) != 64 || len(out) != 32 || !allZero(in[4:20]) || !allZero(in[20:22]) || !allZero(in[24:]) {
		return 3
	}
	var at byte
	switch binary.BigEndian.Uint16(in[22:24]) {
	case 4:
		at = 2
	case 5:
		at = 0
	case 6:
		at = 1
	default:
		return 2
	}
	out[12] = 0x80      // valid
	out[16] = 24 - 8*at // LSB-relative offset within the header DWORD
	out[17] = 8         // width
	out[19] = 156       // virtual header DWORD: bytes624..627
	return 0
}
