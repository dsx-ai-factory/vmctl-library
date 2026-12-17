// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package nvconfig

import "encoding/binary"

// Identity reports the modeled board's base identifiers. Only the single base
// identity is described; no contiguous allocation range or writable identity
// capability is inferred from the board's independently addressed functions.
func Identity(kind uint32, mac [6]byte, guid uint64) (FixedProfile, bool) {
	var b []byte
	switch kind {
	case 2:
		b = make([]byte, 16)
		copy(b[2:8], mac[:])
		binary.BigEndian.PutUint64(b[8:], guid)
	case 3:
		b = make([]byte, 8)
		binary.BigEndian.PutUint16(b[4:], 1)
		binary.BigEndian.PutUint16(b[6:], 1)
	default:
		return FixedProfile{}, false
	}
	return FixedProfile{Value: b}, true
}
