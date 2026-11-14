// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: MIT

package hws

import (
	"bytes"
	"encoding/binary"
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
