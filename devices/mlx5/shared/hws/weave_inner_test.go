// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package hws

import (
	"encoding/binary"
	"encoding/hex"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/ethernet"
	"testing"
)

func TestWeaveCapturedInnerSelector(t *testing.T) {
	raw, err := hex.DecodeString("000000000000000000000000000000000000003d000000000000000000000000400605040000914300000000000000002c2d000028292a2b00000000000000000000000000000000000000000000000000000000000000000000000000000000ffffffffffffffffffffffff10130000ffffffffffffffffffffffffffff0000")
	if err != nil {
		t.Fatal(err)
	}
	var ctx [128]byte
	copy(ctx[:], raw)
	// Distinct inner/outer addresses ensure encapsulation is not confused.
	frame := make([]byte, 92)
	binary.BigEndian.PutUint16(frame[12:], 0x800)
	frame[14] = 0x45
	frame[23] = 17
	binary.BigEndian.PutUint16(frame[16:], 78)
	copy(frame[26:30], []byte{192, 0, 2, 2})
	copy(frame[30:34], []byte{192, 0, 2, 0})
	binary.BigEndian.PutUint16(frame[36:], 4789)
	binary.BigEndian.PutUint16(frame[38:], 58)
	frame[42] = 8
	copy(frame[50:56], []byte{2, 3, 4, 5, 6, 7})
	copy(frame[56:62], []byte{8, 9, 10, 11, 12, 13})
	binary.BigEndian.PutUint16(frame[62:], 0x800)
	frame[64] = 0x45
	binary.BigEndian.PutUint16(frame[66:], 28)
	frame[73] = 1
	copy(frame[76:80], []byte{172, 16, 2, 0})
	copy(frame[80:84], []byte{172, 16, 2, 2})
	match := ethernet.PacketMatch(frame)
	binary.BigEndian.PutUint32(match[216:], 0x12345678)
	var want [44]byte
	copy(want[0:4], []byte{0x12, 0x34, 0x56, 0x78})
	copy(want[4:8], []byte{172, 16, 2, 2})
	copy(want[8:12], []byte{192, 0, 2, 2})
	want[13] = 0x10
	copy(want[16:20], []byte{6, 7, 8, 0})
	copy(want[20:24], []byte{2, 3, 4, 5})
	copy(want[24:30], []byte{8, 9, 10, 11, 12, 13})
	var cache TagCache
	gvmi := func(uint16) (uint16, bool) { return 0, true }
	for _, format := range []byte{4, 5} {
		got, err := selectTagFormat(&ctx, match, format, gvmi, &cache)
		if err != nil || got != want {
			t.Fatalf("format%d got%x want%x err%v", format, got, want, err)
		}
		legacy, err := selectTagFormatLegacy(&ctx, match, format, gvmi)
		if err != nil || legacy != want {
			t.Fatalf("legacy %x %v", legacy, err)
		}
	}
	// No stale inner fields when packet is not a recognized tunnel.
	frame[42] = 0
	match = ethernet.PacketMatch(frame)
	got, err := selectTagFormat(&ctx, match, 4, gvmi, &cache)
	if err != nil {
		t.Fatal(err)
	}
	for _, i := range []int{4, 5, 6, 7, 12, 13, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29} {
		if got[i] != 0 {
			t.Fatalf("non tunnel inner byte%d=%x", i, got[i])
		}
	}
	// Fragment and VLAN classification use the inner header, independently.
	set(match[128:], "fte_match_set_lyr_2_4", "ip_version", 4)
	set(match[128:], "fte_match_set_lyr_2_4", "frag", 1)
	set(match[128:], "fte_match_set_lyr_2_4", "cvlan_tag", 1)
	got, err = selectTagFormat(&ctx, match, 4, gvmi, &cache)
	if err != nil || got[12] != 0x10 || got[13] != 0x12 {
		t.Fatalf("inner flags %x %v", got, err)
	}
	legacy, err := selectTagFormatLegacy(&ctx, match, 4, gvmi)
	if err != nil || legacy != got {
		t.Fatal("flag paths differ")
	}
}
func TestInnerAddressSelectorsFamilyGating(t *testing.T) {
	for _, tc := range []struct{ hl, at, family int }{{264, 172, 4}, {268, 188, 4}, {288, 176, 6}, {292, 180, 6}, {296, 184, 6}, {300, 188, 6}, {320, 160, 6}, {324, 164, 6}, {328, 168, 6}, {332, 172, 6}} {
		var ctx [128]byte
		ctx[38] = byte(tc.hl / 4)
		for i := 0; i < 4; i++ {
			ctx[96+i] = 255
		}
		var match [512]byte
		set(match[:], "fte_match_set_lyr_2_4", "ip_version", 4)
		for i := 128; i < 192; i++ {
			match[i] = byte(i)
		}
		var cache TagCache
		gvmi := func(uint16) (uint16, bool) { return 0, true }
		for _, family := range []int{0, 4, 6} {
			set(match[128:], "fte_match_set_lyr_2_4", "ip_version", uint64(family))
			var want [44]byte
			if family == tc.family {
				copy(want[:4], match[tc.at:tc.at+4])
			}
			got, err := selectTagFormat(&ctx, match, 4, gvmi, &cache)
			if err != nil || got != want {
				t.Fatalf("HL%d family%d got%x want%x %v", tc.hl, family, got, want, err)
			}
			legacy, err := selectTagFormatLegacy(&ctx, match, 4, gvmi)
			if err != nil || legacy != want {
				t.Fatalf("legacy HL%d %x %v", tc.hl, legacy, err)
			}
		}
	}
}
