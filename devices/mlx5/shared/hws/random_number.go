// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package hws

import "encoding/binary"

// These private match-buffer bytes carry parser metadata, not FTE wire fields.
// They are outside the header ranges overwritten by packet reparsing and are
// separate from passive PLB metadata at bytes 504..506.
const randomNumberOffset = 500

// SetRandomNumber supplies the caller-owned packet's 16-bit parser random value.
// Both selector executors expose it at hardware parser bytes 476 and 477.
func SetRandomNumber(match *[512]byte, value uint16) {
	binary.BigEndian.PutUint16(match[randomNumberOffset:randomNumberOffset+2], value)
}
