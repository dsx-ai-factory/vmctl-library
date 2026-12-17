// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package subfunction

import (
	"crypto/sha256"
	"encoding/binary"
)

// MAC derives a stable local unicast address for one parent's SF function.
// Hash the full identity instead of adding the function to the parent: adding
// offsets overlaps SF ranges on adjacent cards and CX9's plane identity bits.
// This is a 46-bit derived address, not a global reservation; administrators
// still own uniqueness of explicitly configured addresses on their networks.
func MAC(parent [6]byte, function uint16) [6]byte {
	const domain = "vmctl/mlx5/sf-mac/v1"
	var identity [len(domain) + 8]byte
	copy(identity[:], domain)
	copy(identity[len(domain):], parent[:])
	binary.BigEndian.PutUint16(identity[len(domain)+6:], function)
	sum := sha256.Sum256(identity[:])
	mac := [6]byte(sum[:6])
	mac[0] = mac[0]&0xfc | 2
	return mac
}
