// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package hws

import "testing"

func TestKernelSharedRTCDefaultWire(t *testing.T) {
	in := make([]byte, 64)
	in[2] = 255
	in[3] = 255
	in[16] = 4
	in[24] = 0xc0
	in[25] = 254
	in[26] = 0x80
	if !SharedRTCDefaultCreate(in) {
		t.Fatal("captured shared default table rejected")
	}
	for _, at := range []int{4, 9, 15, 17, 23, 28, 48, 63} {
		bad := append([]byte(nil), in...)
		bad[at] = 1
		if SharedRTCDefaultCreate(bad) {
			t.Fatalf("reserved byte%d accepted", at)
		}
	}
	for _, v := range []struct {
		at    int
		value byte
	}{{2, 0}, {16, 0}, {24, 0xc1}, {25, 255}, {26, 0x81}, {27, 17}} {
		bad := append([]byte(nil), in...)
		bad[v.at] = v.value
		if SharedRTCDefaultCreate(bad) {
			t.Fatal("invalid default table accepted", v)
		}
	}
	if SharedRTCDefaultCreate(in[:63]) {
		t.Fatal("truncated request accepted")
	}
}
