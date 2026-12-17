// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import "math/bits"

func multiplyDivide(function uint32, a, b uint64, narrow bool) (uint64, bool) {
	if narrow {
		switch function {
		case 0:
			return word(uint64(uint32(a) * uint32(b))), true
		case 4:
			if uint32(b) == 0 {
				return ^uint64(0), true
			}
			return word(uint64(int32(a) / int32(b))), true
		case 5:
			if uint32(b) == 0 {
				return ^uint64(0), true
			}
			return word(uint64(uint32(a) / uint32(b))), true
		case 6:
			if uint32(b) == 0 {
				return word(a), true
			}
			return word(uint64(int32(a) % int32(b))), true
		case 7:
			if uint32(b) == 0 {
				return word(a), true
			}
			return word(uint64(uint32(a) % uint32(b))), true
		default:
			return 0, false
		}
	}
	switch function {
	case 0:
		return a * b, true
	case 1:
		hi, _ := bits.Mul64(a, b)
		if int64(a) < 0 {
			hi -= b
		}
		if int64(b) < 0 {
			hi -= a
		}
		return hi, true
	case 2:
		hi, _ := bits.Mul64(a, b)
		if int64(a) < 0 {
			hi -= b
		}
		return hi, true
	case 3:
		hi, _ := bits.Mul64(a, b)
		return hi, true
	case 4:
		if b == 0 {
			return ^uint64(0), true
		}
		return uint64(int64(a) / int64(b)), true
	case 5:
		if b == 0 {
			return ^uint64(0), true
		}
		return a / b, true
	case 6:
		if b == 0 {
			return a, true
		}
		return uint64(int64(a) % int64(b)), true
	case 7:
		if b == 0 {
			return a, true
		}
		return a % b, true
	}
	return 0, false
}
