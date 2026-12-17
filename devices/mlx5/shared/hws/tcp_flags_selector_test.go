// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package hws

import "testing"

func TestOuterTCPFlagsSelector(t *testing.T) {
	// Linux HWS definer.h places eth_l4_outer.tcp_flags at parser byte101.
	var context [128]byte
	context[51], context[127] = 101, 0xff
	resolver := func(uint16) (uint16, bool) { return 0, true }
	for _, format := range []byte{4, 5} {
		var cache TagCache
		for _, family := range []uint64{4, 6} {
			for _, proto := range []uint64{6, 17} {
				for flags := uint64(0); flags < 256; flags++ {
					var match [512]byte
					set(match[:], "fte_match_set_lyr_2_4", "ip_version", family)
					set(match[:], "fte_match_set_lyr_2_4", "ip_protocol", proto)
					set(match[:], "fte_match_set_lyr_2_4", "tcp_flags", flags)
					got, err := SelectTag(&context, match, format, resolver, &cache)
					legacy, oldErr := selectTagFormatLegacy(&context, match, format, resolver)
					var want [44]byte
					if proto == 6 {
						want[31] = byte(flags)
					}
					if err != nil || oldErr != nil || got != want || legacy != want {
						t.Fatalf("format=%d family=%d proto=%d flags=%x: got=%x legacy=%x want=%x err=%v oldErr=%v", format, family, proto, flags, got, legacy, want, err, oldErr)
					}
				}
			}
		}
	}
	// Enabling flags must not silently enable neighboring integrity bits.
	context[51], context[127] = 100, 4
	var cache TagCache
	if _, err := SelectTag(&context, [512]byte{}, 4, resolver, &cache); err == nil {
		t.Fatal("unsupported neighboring parser bit accepted")
	}
}
