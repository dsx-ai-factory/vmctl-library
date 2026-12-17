// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
// Package nvconfig supplies wire profiles; devices retain configuration authority.
package nvconfig

import "encoding/binary"

const InternalCPU uint32 = 0x0c
const InternalCPUCap uint32 = 0x0d

// EmbeddedCPU returns the immutable embedded-CPU profile used by BF3 and BF4.
// This is a wire value, not storage, reset behavior or permission to change mode.
func EmbeddedCPU(kind uint32) ([]byte, bool) {
	var word uint32
	switch kind {
	case InternalCPU:
		word = 1
	case InternalCPUCap:
		word = 1<<30 | 1<<25
	default:
		return nil, false
	}
	out := make([]byte, 16)
	binary.BigEndian.PutUint32(out, word)
	return out, true
}
