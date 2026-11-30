// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package hws

import "testing"

func TestRandomNumberSelector(t *testing.T) {
	// T107 GTA rejection selected low random bit at tag byte21 through DW119.
	for _, format := range []byte{4, 5} {
		for _, mask := range []uint16{1, 0xff, 0x8000, 0xffff} {
			var ctx [128]byte
			ctx[35], ctx[116], ctx[117] = 119, byte(mask>>8), byte(mask)
			var cache TagCache
			for _, value := range []uint16{0, 1, 2, 255, 256, 0x8000, 0xabcd, 0xffff} {
				var match [512]byte
				SetRandomNumber(&match, value)
				var want [44]byte
				want[20], want[21] = byte(value>>8)&byte(mask>>8), byte(value)&byte(mask)
				got, err := SelectTag(&ctx, match, format, func(uint16) (uint16, bool) { return 0, true }, &cache)
				legacy, oldErr := selectTagFormatLegacy(&ctx, match, format, func(uint16) (uint16, bool) { return 0, true })
				if err != nil || oldErr != nil || got != want || legacy != want {
					t.Fatalf("format%d mask%x value%x: got%x legacy%x want%x errors %v %v", format, mask, value, got, legacy, want, err, oldErr)
				}
			}
		}
	}
	var ctx [128]byte
	ctx[35], ctx[118] = 119, 1 // Reserved bits adjacent to the random field.
	if _, err := SelectTag(&ctx, [512]byte{}, 4, func(uint16) (uint16, bool) { return 0, true }, new(TagCache)); err == nil {
		t.Fatal("reserved selector accepted")
	}
}

func TestRandomNumberSurvivesReparse(t *testing.T) {
	var match [512]byte
	SetRandomNumber(&match, 0xa501)
	frame := make([]byte, 14)
	frame[12], frame[13] = 8, 6
	p := Packet{Frame: frame, MaxFrame: 65535}
	if !p.Refresh(&match) {
		t.Fatal("reparse failed")
	}
	var ctx [128]byte
	ctx[35], ctx[116], ctx[117] = 119, 255, 255
	got, err := SelectTag(&ctx, match, 4, func(uint16) (uint16, bool) { return 0, true }, new(TagCache))
	if err != nil || got[20] != 0xa5 || got[21] != 1 {
		t.Fatalf("random metadata changed: %x %v", got, err)
	}
}
