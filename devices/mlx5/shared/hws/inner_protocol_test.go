// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: Apache-2.0
package hws

import (
	"encoding/hex"
	"testing"
)

func TestCapturedVXLANInnerProtocolSelector(t *testing.T) {
	raw, err := hex.DecodeString("000000000000000000000000000000000000003d000000000000000000000000070605040000914000000000000000002c2d4f0028292a2b00000000000000000000000000000000000000000000000000000000000000000000000000000000ffffffffffffffff30000000101f0000ffffffffffffffffffffffffffffff00")
	if err != nil {
		t.Fatal(err)
	}
	var ctx [128]byte
	copy(ctx[:], raw)
	gvmi := func(uint16) (uint16, bool) { return 0, true }
	var cache TagCache
	for _, family := range []uint64{0, 4, 6} {
		for proto := uint64(0); proto < 256; proto++ {
			var match [512]byte
			set(match[:], "fte_match_set_lyr_2_4", "ip_version", 4)
			set(match[:], "fte_match_set_lyr_2_4", "ip_protocol", 17)
			set(match[128:], "fte_match_set_lyr_2_4", "ip_version", family)
			set(match[128:], "fte_match_set_lyr_2_4", "ip_protocol", proto)
			for _, format := range []byte{4, 5} {
				got, err := selectTagFormat(&ctx, match, format, gvmi, &cache)
				if err != nil {
					t.Fatal(err)
				}
				want := byte(proto)
				if family == 0 {
					want = 0
				}
				if got[30] != want {
					t.Fatalf("family%d protocol%d tag byte30=%d want%d", family, proto, got[30], want)
				}
				legacy, err := selectTagFormatLegacy(&ctx, match, format, gvmi)
				if err != nil || legacy != got {
					t.Fatalf("legacy/cached disagreement: %x %x %v", legacy, got, err)
				}
			}
		}
	}
	// Support is limited to the captured protocol byte. Neighboring unsupported
	// parser selections must retain their diagnostics.
	for _, src := range []byte{78, 80} {
		var bad [128]byte
		bad[51], bad[127] = src, 0xff
		var match [512]byte
		var cache TagCache
		if _, err := selectTagFormat(&bad, match, 4, gvmi, &cache); err == nil {
			t.Fatalf("unsupported parser byte%d accepted", src)
		}
	}
}
