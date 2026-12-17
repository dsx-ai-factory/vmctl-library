// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package functioncontrol

import "testing"

func TestVportSnapshotWireValidation(t *testing.T) {
	v := VportSnapshot{Nonce: 42, Admin: 2, Up: true}
	for i := range v.Context {
		v.Context[i] = byte(i)
	}
	v.CapsValid = true
	v.CurrentCaps[255] = 0xaa
	v.MaximumCaps[0] = 0xbb
	v.CurrentCaps2[255] = 0xcc
	v.MaximumCaps2[0] = 0xdd
	v.Counters[0] = [4]uint64{1, 0x123456789abcdef0, 3, 4}
	v.Counters[2] = [4]uint64{5, 6, 7, 8}
	v.Counts = [3]byte{64, 1, 64}
	v.Lists[0][511] = 0xa5
	v.Lists[1][7] = 0x55
	v.Lists[2][255] = 0x77
	b := v.Encode()
	if string(b[2848:2856]) != "\x12\x34\x56\x78\x9a\xbc\xde\xf0" {
		t.Fatal("counter wire layout truncated or reordered")
	}
	if got, ok := DecodeVport(b[:]); !ok || got != v {
		t.Fatal("snapshot corrupted")
	}
	for _, i := range []int{0, 16, 17, 18, 19, 20, 21, 23, 280 + 512 + 8, 280 + 1024 + 256} {
		bad := b
		bad[i] = 255
		if _, ok := DecodeVport(bad[:]); ok {
			t.Fatalf("invalid field %d accepted", i)
		}
	}
	for n := 0; n < VportSize; n++ {
		if _, ok := DecodeVport(b[:n]); ok {
			t.Fatal("truncation accepted")
		}
	}
	old := b
	copy(old[:8], "MLX5VP04")
	if _, ok := DecodeVport(old[:]); ok {
		t.Fatal("older snapshot accepted")
	}
	v.Nonce = 0
	b = v.Encode()
	if _, ok := DecodeVport(b[:]); ok {
		t.Fatal("unbound snapshot accepted")
	}
}
