// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
// Package steering implements matching primitives without owning flow tables,
// capabilities, packet buffers or device resources. Callers validate firmware
// layouts and retain responsibility for rule ownership and destination lifetime.
package steering

import "encoding/binary"

// SignificantWords returns the nonzero complete 64-bit spans of a match mask.
func SignificantWords(mask []byte) []int {
	var words []int
	for i := 0; i+8 <= len(mask); i += 8 {
		if binary.BigEndian.Uint64(mask[i:i+8]) != 0 {
			words = append(words, i)
		}
	}
	return words
}

// Matches compares validated 512-byte firmware match buffers at cached offsets.
func Matches(match *[512]byte, words []int, mask, value []byte) bool {
	for _, i := range words {
		maskWord := binary.BigEndian.Uint64(mask[i : i+8])
		matchWord := binary.BigEndian.Uint64(match[i : i+8])
		valueWord := binary.BigEndian.Uint64(value[i : i+8])
		if matchWord&maskWord != valueWord&maskWord {
			return false
		}
	}
	return true
}
