// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package hws

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestDynamicPLBQueryAndSelectorAgreement(t *testing.T) {
	for _, tc := range []struct {
		id     uint16
		offset int
		want   byte
	}{{4, 506, 0x35}, {5, 504, 0x81}, {6, 505, 0xa2}} {
		in := make([]byte, 64)
		binary.BigEndian.PutUint16(in, 0xb31)
		binary.BigEndian.PutUint16(in[22:], tc.id)
		out := make([]byte, 32)
		if status := QueryMatchSelectField(in, out); status != 0 {
			t.Fatalf("query %d status%d", tc.id, status)
		}
		width := int(out[17])
		start := int(out[19])*32 + (-(int(out[16]) + width) & 31)
		if out[12] != 0x80 || width != 8 || start != (624+tc.offset-504)*8 {
			t.Fatalf("layout %x", out)
		}
		var ctx [128]byte
		ctx[38] = out[19]
		ctx[96+start/8%4] = 0xff
		var match [512]byte
		match[tc.offset] = tc.want
		var cache TagCache
		gvmi := func(uint16) (uint16, bool) { return 0, true }
		got, err := selectTagFormat(&ctx, match, 4, gvmi, &cache)
		if err != nil || got[start/8%4] != tc.want {
			t.Fatalf("tag %x err%v", got, err)
		}
		legacy, err := selectTagFormatLegacy(&ctx, match, 4, gvmi)
		if err != nil || legacy != got {
			t.Fatal("selector disagreement")
		}
		match[tc.offset] = 0
		got, err = selectTagFormat(&ctx, match, 4, gvmi, &cache)
		if err != nil || got != [44]byte{} {
			t.Fatal("default Ethernet metadata")
		}
	}
}
func TestDynamicPLBRejectsUnknownAndMalformed(t *testing.T) {
	in := make([]byte, 64)
	binary.BigEndian.PutUint16(in, 0xb31)
	in[23] = 5
	out := make([]byte, 32)
	for _, id := range []byte{0, 1, 2, 3, 7, 255} {
		in[23] = id
		if QueryMatchSelectField(in, out) != 2 || !bytes.Equal(out, make([]byte, 32)) {
			t.Fatal("unsupported layout advertised")
		}
	}
	in[23] = 5
	for _, at := range []int{4, 6, 8, 16, 20, 21, 24, 63} {
		in[at] = 1
		if QueryMatchSelectField(in, out) != 3 {
			t.Fatalf("reserved %d", at)
		}
		in[at] = 0
	}
	if QueryMatchSelectField(in[:63], out) != 3 || QueryMatchSelectField(in, out[:31]) != 3 {
		t.Fatal("short buffer")
	}
}
