// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package uctx

import (
	"encoding/binary"
	"testing"
)

func TestToolsContextRequiresOwnerPermissionAndExactCapability(t *testing.T) {
	p := make([]byte, 64)
	binary.BigEndian.PutUint32(p[16:], ToolsResources)
	if _, cap, st := Decode(0xa04, p, 16, true); st != 0 || cap != ToolsResources {
		t.Fatal("tools context rejected", st)
	}
	if _, _, st := Decode(0xa04, p, 16, false); st == 0 {
		t.Fatal("restricted attachment granted tools")
	}
	for _, caps := range []uint32{1, 2, 5, 0xffffffff} {
		binary.BigEndian.PutUint32(p[16:], caps)
		if _, _, st := Decode(0xa04, p, 16, true); st == 0 {
			t.Fatal("unknown context capabilities accepted")
		}
	}
	binary.BigEndian.PutUint32(p[16:], 0)
	p[2] = 1
	if _, _, st := Decode(0xa04, p, 16, true); st == 0 {
		t.Fatal("a user context allocated another security context")
	}
	if ToolsOpcode(0x800) || ToolsOpcode(0x500) || ToolsOpcode(0x109) {
		t.Fatal("tools scope granted allocation/mutable HCA config")
	}
}
