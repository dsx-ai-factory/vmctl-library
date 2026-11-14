// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: MIT
package hws

import (
	"encoding/hex"
	"testing"
)

func TestCapturedVXLANInnerTTLSelector(t *testing.T) {
	// RTC 125, definer 44 captured from the HTTP download's decapsulation path.
	raw, err := hex.DecodeString("000000000000000000000000000000000000003d000000000000000000000000430a06050302949300000004000000004f6263001c2c2d4e00000000000000000000000000000000000000000000000000000000ffffffff20000000000c0000ffff000000ffffffffffffffffffffff101f0000ffffffff10ffffffffffff00")
	if err != nil {
		t.Fatal(err)
	}
	var ctx [128]byte
	copy(ctx[:], raw)
	gvmi := func(uint16) (uint16, bool) { return 0, true }
	var cache TagCache
	for _, family := range []uint64{0, 4, 6} {
		for ttl := uint64(0); ttl < 256; ttl++ {
			var match [512]byte
			set(match[:], "fte_match_set_lyr_2_4", "ip_version", 4)
			set(match[:], "fte_match_set_lyr_2_4", "ttl_hoplimit", 99)
			set(match[128:], "fte_match_set_lyr_2_4", "ip_version", family)
			set(match[128:], "fte_match_set_lyr_2_4", "ttl_hoplimit", ttl)
			for _, format := range []byte{5} {
				got, err := selectTagFormat(&ctx, match, format, gvmi, &cache)
				if err != nil {
					t.Fatal(err)
				}
				want := byte(ttl)
				if family == 0 {
					want = 0
				}
				if got[27] != want {
					t.Fatalf("family %d TTL %d: tag[27]=%d want %d", family, ttl, got[27], want)
				}
				legacy, err := selectTagFormatLegacy(&ctx, match, format, gvmi)
				if err != nil || legacy != got {
					t.Fatalf("legacy/cached mismatch: %x %x %v", legacy, got, err)
				}
			}
		}
	}
}
