// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package hws

import (
	"encoding/hex"
	"testing"
)

func TestDirectTagPlanCombinesCopies(t *testing.T) {
	var context [128]byte
	context[38] = 64
	context[39] = 65
	for i := 96; i < 104; i++ {
		context[i] = 0xff
	}
	p := compileTagPlan(context, 4)
	if len(p.ops) != 2 || p.ops[0].size != 4 || p.ops[1].size != 4 {
		t.Fatalf("IPv4 address spans: %+v", p.ops)
	}
	// Contiguous IPv6 words become a single 16-byte copy.
	for i, at := range []int{38, 39, 32, 33} {
		context[at] = byte(68 + i)
	}
	for i := 96; i < 112; i++ {
		context[i] = 0xff
	}
	p = compileTagPlan(context, 4)
	if len(p.ops) != 1 || p.ops[0].size != 16 || p.ops[0].kind != tagIPv6 {
		t.Fatalf("IPv6 address span: %+v", p.ops)
	}
}

func TestSourceQPNPlanMatchesLegacyAndKeepsControlByteUnsupported(t *testing.T) {
	var context [128]byte
	context[35] = 29
	context[117], context[118], context[119] = 0xff, 0xff, 0xff
	p := compileTagPlan(context, 4)
	if len(p.ops) != 1 || p.ops[0].kind != tagCopy || p.ops[0].src != 65 || p.ops[0].size != 3 {
		t.Fatalf("QPN extraction plan: %+v", p.ops)
	}
	var cache TagCache
	for _, qpn := range []uint32{0, 1, 0x123456, 0xffffff} {
		var match [512]byte
		set(match[64:], "fte_match_set_misc", "source_sqn", uint64(qpn))
		source := func(uint16) (uint16, bool) { return 7, true }
		actual, err := SelectTag(&context, match, 4, source, &cache)
		if err != nil {
			t.Fatal(err)
		}
		legacy, err := selectTagFormatLegacy(&context, match, 4, source)
		if err != nil || actual != legacy || actual[21] != byte(qpn>>16) || actual[22] != byte(qpn>>8) || actual[23] != byte(qpn) {
			t.Fatalf("QPN %x actual=%x legacy=%x err=%v", qpn, actual, legacy, err)
		}
	}
	// The neighboring force-loopback/requestor bits are not source QPN bits.
	context[116] = 1
	if _, err := SelectTag(&context, [512]byte{}, 4, func(uint16) (uint16, bool) { return 0, true }, &cache); err == nil {
		t.Fatal("unsupported control bit accepted")
	}
}

func TestIPVersionSelectorCapturedKernelLayout(t *testing.T) {
	// Parser byte56 high nibble is eth_l3_outer.ip_version in Linux hws/definer.h.
	// These are the selector/mask positions captured from the kernel rule.
	var context [128]byte
	context[52], context[120] = 56, 0xf0
	resolver := func(uint16) (uint16, bool) { return 0, true }
	for _, format := range []byte{4, 5} {
		var cache TagCache
		for family := uint64(0); family < 16; family++ {
			var match [512]byte
			set(match[:], "fte_match_set_lyr_2_4", "ip_version", family)
			direct, err := SelectTag(&context, match, format, resolver, &cache)
			legacy, oldErr := selectTagFormatLegacy(&context, match, format, resolver)
			if err != nil || oldErr != nil {
				t.Fatalf("family %d: %v %v", family, err, oldErr)
			}
			var want [44]byte
			if family == 4 || family == 6 {
				want[24] = byte(family) << 4
			}
			if direct != want || legacy != want {
				t.Fatalf("family %d direct=%x legacy=%x want=%x", family, direct, legacy, want)
			}
		}
	}
	// Do not claim the neighboring IHL bits are implemented.
	context[120] = 0xff
	if _, err := SelectTag(&context, [512]byte{}, 4, resolver, new(TagCache)); err == nil {
		t.Fatal("unsupported IHL accepted")
	}
}

func TestFragmentSelectorCapturedKernelDefiner(t *testing.T) {
	raw, err := hex.DecodeString("000000000000000000000000000000000000003d00000000000000000000000008020100000094090000000000000000000000003864000000000000000000000000000000000000000000000000000000000000000000000000000000000000ffff0000ffff0000ffffffff00330000ffff0000fffffffff002000000000000")
	if err != nil || len(raw) != 128 {
		t.Fatalf("descriptor: %d %v", len(raw), err)
	}
	var context [128]byte
	copy(context[:], raw)
	resolver := func(uint16) (uint16, bool) { return 0, true }
	for _, format := range []byte{4, 5} {
		var cache TagCache
		for _, family := range []uint64{4, 6} {
			for _, fragment := range []uint64{0, 1} {
				var match [512]byte
				set(match[:], "fte_match_set_lyr_2_4", "ip_version", family)
				set(match[:], "fte_match_set_lyr_2_4", "frag", fragment)
				actual, err := SelectTag(&context, match, format, resolver, &cache)
				legacy, oldErr := selectTagFormatLegacy(&context, match, format, resolver)
				if err != nil || oldErr != nil || actual != legacy || actual[24] != byte(family)<<4 || actual[25] != byte(fragment)<<1 {
					t.Fatalf("family %d fragment %d: actual=%x legacy=%x errors=%v/%v", family, fragment, actual, legacy, err, oldErr)
				}
			}
		}
	}
	for _, unsupported := range []byte{1, 4, 8, 16, 32, 64, 128} {
		context[121] = unsupported
		if _, err := SelectTag(&context, [512]byte{}, 4, resolver, new(TagCache)); err == nil {
			t.Fatalf("unsupported bit %x accepted", unsupported)
		}
	}
}
