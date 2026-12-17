// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package hws

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"testing"

	"github.com/NVIDIA/vmctl/devices/mlx5/shared/ethernet"
)

func TestGREInnerTTLSelector(t *testing.T) {
	var ctx [128]byte
	ctx[50], ctx[126] = 78, 0xff // Captured inner TTL byte selector.
	gvmi := func(uint16) (uint16, bool) { return 0, true }
	for _, ipv6 := range []bool{false, true} {
		var cache TagCache
		inner := benchmarkUDPFrame(ipv6)
		at := 22
		if ipv6 {
			at = 21
		}
		for _, ttl := range []byte{64, 63, 1, 0} {
			inner[at] = ttl
			frame := append(bytes.Clone(greMissFrame(false)[:42]), inner...)
			binary.BigEndian.PutUint16(frame[16:], uint16(len(frame)-14))
			match := ethernet.PacketMatch(frame)
			got, err := selectTagFormat(&ctx, match, 4, gvmi, &cache)
			ref, refErr := selectTagFormatLegacy(&ctx, match, 4, gvmi)
			if err != nil || refErr != nil || got != ref || got[30] != ttl {
				t.Fatalf("IPv6=%t TTL=%d tag=%x reference=%x errors=%v,%v", ipv6, ttl, got, ref, err, refErr)
			}
		}
		// Reusing the plan on non-IP must clear the old inner TTL.
		got, err := selectTagFormat(&ctx, ethernet.PacketMatch(greMissFrame(false)), 4, gvmi, &cache)
		if err != nil || got[30] != 0 {
			t.Fatalf("ARP retained inner TTL: %x %v", got, err)
		}
	}
}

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
