// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package hws

import "encoding/binary"

// SharedRTCDefaultCreate recognizes the kernel HWS default FDB table wire
// shape. The device must independently authorize the shared kernel UID and
// switch-manager role; this decoder grants no resource ownership or root access.
func SharedRTCDefaultCreate(in []byte) bool {
	if len(in) != 64 || binary.BigEndian.Uint16(in[2:4]) != 0xffff || in[16] != 4 {
		return false
	}
	for _, span := range [][]byte{in[4:16], in[17:24], in[28:]} {
		for _, b := range span {
			if b != 0 {
				return false
			}
		}
	}
	return in[24]&^byte(0xc0) == 0 && in[25] < 255 && in[26] == 0x80 && in[27] <= 16
}
