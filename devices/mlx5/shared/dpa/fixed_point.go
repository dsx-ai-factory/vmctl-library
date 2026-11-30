// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

// reciprocalQ16 models signed Q16.16 division with truncation toward zero.
// Public DPACC documents the Q format, not a bit-exact hardware approximation.
// Undefined zero and unrepresentable results trap rather than invent saturation.
func reciprocalQ16(input uint64) (uint64, error) {
	x := int64(int32(input))
	if x == 0 {
		return 0, ErrRange
	}
	result := (int64(1) << 32) / x
	if result < -1<<31 || result > 1<<31-1 {
		return 0, ErrRange
	}
	return uint64(result), nil
}
