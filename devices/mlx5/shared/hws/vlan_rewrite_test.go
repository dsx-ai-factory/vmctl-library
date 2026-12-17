// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package hws

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestCapturedVLANRewrite(t *testing.T) {
	// Captured DOCA MODIFY_STC: SET OUT_FIRST_VID, offset0, length16.
	var ctx [128]byte
	ctx[7], ctx[18], ctx[19] = 1, 6, 6
	copy(ctx[32:], []byte{0x10, 0x17, 0, 16, 0, 0, 0xff, 0xff})
	if _, err := DecodeSTC(0xa, ctx[:]); err != nil {
		t.Fatalf("captured descriptor rejected: %v", err)
	}
	op, ok := InlinePacketSet(ctx[32:48])
	if !ok {
		t.Fatal("inline VLAN template rejected")
	}
	plan, err := CompileRewrite([][8]byte{op})
	if err != nil {
		t.Fatal(err)
	}
	for _, owned := range []bool{false, true} {
		for _, tpid := range []uint16{0x8100, 0x88a8} {
			for _, ether := range []uint16{0x800, 0x86dd, 0x806, 0x8100} {
				frame := bytes.Repeat([]byte{0xa5}, 64)
				binary.BigEndian.PutUint16(frame[12:], tpid)
				binary.BigEndian.PutUint16(frame[14:], 0xa005)
				binary.BigEndian.PutUint16(frame[16:], ether)
				original := bytes.Clone(frame)
				var match [512]byte
				args := make([]byte, 8)
				binary.BigEndian.PutUint32(args[4:], 0xb006)
				got, err := plan.Apply(frame, owned, args, &match)
				if err != nil {
					t.Fatal(err)
				}
				want := bytes.Clone(original)
				binary.BigEndian.PutUint16(want[14:], 0xb006)
				if !bytes.Equal(got, want) {
					t.Fatalf("VLAN rewrite got %x want %x", got, want)
				}
				for field, want := range map[string]uint64{"first_vid": 6, "first_cfi": 1, "first_prio": 5} {
					if v := get(match[:], "fte_match_set_lyr_2_4", field); v != want {
						t.Fatalf("%s=%d want %d", field, v, want)
					}
				}
				if !owned && !bytes.Equal(frame, original) {
					t.Fatal("borrowed packet mutated")
				}
			}
		}
	}
	for _, size := range []int{0, 13, 14, 16, 17} {
		frame := bytes.Repeat([]byte{0xa5}, size)
		if size >= 14 {
			binary.BigEndian.PutUint16(frame[12:], 0x8100)
		}
		before := bytes.Clone(frame)
		var match [512]byte
		original := match
		if _, err := plan.Apply(frame, true, make([]byte, 8), &match); err == nil || !bytes.Equal(frame, before) || match != original {
			t.Fatal("invalid tag did not fail atomically")
		}
	}
	frame := make([]byte, 64)
	binary.BigEndian.PutUint16(frame[12:], 0x800)
	var match [512]byte
	if _, err := plan.Apply(frame, true, make([]byte, 8), &match); err == nil {
		t.Fatal("untagged packet accepted")
	}
}

func TestVLANDefinerTCI(t *testing.T) {
	resolver := func(uint16) (uint16, bool) { return 0, true }
	for _, inner := range []bool{false, true} {
		for _, format := range []byte{4, 5} {
			var ctx [128]byte
			offset, base := 10, 0
			if inner {
				offset, base = 26, 128
			}
			ctx[51], ctx[50] = byte(offset), byte(offset+1)
			ctx[127], ctx[126] = 0xff, 0xff
			var cache TagCache
			for tci := 0; tci < 65536; tci += 257 {
				var match [512]byte
				set(match[base:], "fte_match_set_lyr_2_4", "first_vid", uint64(tci&0xfff))
				set(match[base:], "fte_match_set_lyr_2_4", "first_cfi", uint64(tci>>12&1))
				set(match[base:], "fte_match_set_lyr_2_4", "first_prio", uint64(tci>>13))
				var want [44]byte
				want[31], want[30] = byte(tci>>8), byte(tci)
				got, err := SelectTag(&ctx, match, format, resolver, &cache)
				legacy, oldErr := selectTagFormatLegacy(&ctx, match, format, resolver)
				if err != nil || oldErr != nil || got != want || legacy != want {
					t.Fatalf("inner=%v format=%d TCI=%x got=%x legacy=%x errors=%v,%v", inner, format, tci, got, legacy, err, oldErr)
				}
			}
		}
	}
}
