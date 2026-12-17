// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
// Package uctx decodes bounded mlx5 context requests; models own UID allocation,
// authority, resources and lifetime. Tools contexts are not data-plane owners.
package uctx

import "encoding/binary"

const ToolsResources uint32 = 4

func zero(p []byte) bool {
	for _, v := range p {
		if v != 0 {
			return false
		}
	}
	return true
}

// Decode returns firmware status codes and never changes supplied buffers.
func Decode(op uint16, in []byte, outLen int, allowTools bool) (uid uint16, caps uint32, status byte) {
	size := 16
	if op == 0xa04 {
		size = 64
	} else if op != 0xa06 {
		return 0, 0, 2
	}
	if len(in) != size {
		return 0, 0, 0x50
	}
	if outLen < 16 {
		return 0, 0, 0x51
	}
	if !zero(in[2:10]) {
		return 0, 0, 3
	}
	uid = binary.BigEndian.Uint16(in[10:12])
	if op == 0xa04 {
		caps = binary.BigEndian.Uint32(in[16:20])
		if uid != 0 || !zero(in[12:16]) || !zero(in[20:]) || caps != 0 && (caps != ToolsResources || !allowTools) {
			return 0, 0, 3
		}
	} else if !zero(in[12:]) {
		return 0, 0, 3
	}
	return uid, caps, 0
}
func ToolsOpcode(op uint16) bool {
	return op == 0x805 || op == 0x100 || op == 0x101 || op == 0x822 || op == 0x823
}
