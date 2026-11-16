// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package hws

import (
	"encoding/binary"
	"encoding/hex"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/ethernet"
	"testing"
)

func TestWeaveCapturedVNISelector(t *testing.T) {
	raw, _ := hex.DecodeString("000000000000000000000000000000000000003d000000000000000000000000410e030200009362000000000000000000000000626300000000000000000000000000000000000000000000000000000000000000000000000000000000000000ffffffffffff00ffffffff000000ff20000000001c0000ffff000000000000")
	var ctx [128]byte
	copy(ctx[:], raw)
	f := make([]byte, 92)
	binary.BigEndian.PutUint16(f[12:], 0x800)
	f[14] = 0x45
	f[23] = 17
	binary.BigEndian.PutUint16(f[16:], 78)
	copy(f[30:34], []byte{192, 0, 2, 2})
	binary.BigEndian.PutUint16(f[36:], 4789)
	binary.BigEndian.PutUint16(f[38:], 58)
	f[42] = 8
	binary.BigEndian.PutUint16(f[62:], 0x800)
	f[64] = 0x45
	binary.BigEndian.PutUint16(f[66:], 28)
	f[73] = 1
	var cache TagCache
	gvmi := func(uint16) (uint16, bool) { return 0, true }
	for _, vni := range []uint32{0, 1001, 1002, 0xffffff} {
		binary.BigEndian.PutUint32(f[46:], vni<<8)
		match := ethernet.PacketMatch(f)
		binary.BigEndian.PutUint32(match[224:], 0x00123456)
		var want [44]byte
		copy(want[1:4], []byte{0x12, 0x34, 0x56})
		copy(want[4:7], f[46:49])
		copy(want[8:12], f[30:34])
		want[15] = 17
		want[16] = 0x20
		want[21] = 0x18
		want[24] = 0x12
		want[25] = 0xb5
		got, err := selectTagFormat(&ctx, match, 4, gvmi, &cache)
		if err != nil || got != want {
			t.Fatalf("VNI%d got%x want%x %v", vni, got, want, err)
		}
		legacy, err := selectTagFormatLegacy(&ctx, match, 4, gvmi)
		if err != nil || legacy != want {
			t.Fatalf("legacy%x %v", legacy, err)
		}
		if get(match[64:], "fte_match_set_misc", "vxlan_vni") != uint64(vni) {
			t.Fatal("regular VNI extraction")
		}
		// Reparse clears removed tunnel fields while preserving switch metadata.
		match[236] = 0xab
		set(match[64:], "fte_match_set_misc", "source_sqn", 123)
		p := Packet{Frame: f[50:], MaxFrame: 65536}
		if !p.Refresh(&match) {
			t.Fatal("refresh")
		}
		if !allZero(match[400:408]) || get(match[64:], "fte_match_set_misc", "vxlan_vni") != 0 || match[236] != 0xab || get(match[64:], "fte_match_set_misc", "source_sqn") != 123 {
			t.Fatal("stale tunnel or lost ingress metadata")
		}
	}
	// Reject malformed envelopes; do not classify padding as a VXLAN header.
	for _, at := range []int{42, 43, 49, 36, 38} {
		bad := append([]byte(nil), f...)
		bad[at] ^= 0x80
		m := ethernet.PacketMatch(bad)
		if !allZero(m[400:408]) || get(m[64:], "fte_match_set_misc", "vxlan_vni") != 0 {
			t.Fatalf("malformed byte%d classified", at)
		}
	}
	for _, n := range []int{0, 13, 33, 41, 49, 63} {
		m := ethernet.PacketMatch(f[:n])
		if !allZero(m[400:408]) {
			t.Fatalf("truncated%d", n)
		}
	}
}
