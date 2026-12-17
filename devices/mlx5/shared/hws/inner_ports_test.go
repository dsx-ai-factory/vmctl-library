// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package hws

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/NVIDIA/vmctl/devices/mlx5/shared/ethernet"
)

func TestGREInnerTransportPortSelectors(t *testing.T) {
	var ctx [128]byte
	ctx[39] = 26 // eth_l4_inner source/destination ports at bytes104..107.
	for i := 100; i < 104; i++ {
		ctx[i] = 0xff
	}
	gvmi := func(uint16) (uint16, bool) { return 0, true }
	for _, ipv6 := range []bool{false, true} {
		var cache TagCache
		for _, proto := range []byte{6, 17} {
			l4 := 34
			if ipv6 {
				l4 = 54
			}
			inner := benchmarkUDPFrame(ipv6)
			if proto == 6 {
				inner = append(inner[:l4], make([]byte, 20)...)
				inner[l4+12] = 0x50
				if ipv6 {
					inner[20] = proto
					binary.BigEndian.PutUint16(inner[18:], 20)
				} else {
					inner[23] = proto
					binary.BigEndian.PutUint16(inner[16:], uint16(len(inner)-14))
				}
			}
			for _, ports := range [][2]uint16{{4051, 4050}, {4050, 4051}, {0, 65535}} {
				binary.BigEndian.PutUint16(inner[l4:], ports[0])
				binary.BigEndian.PutUint16(inner[l4+2:], ports[1])
				frame := append(bytes.Clone(greMissFrame(false)[:42]), inner...)
				binary.BigEndian.PutUint16(frame[16:], uint16(len(frame)-14))
				match := ethernet.PacketMatch(frame)
				got, err := selectTagFormat(&ctx, match, 4, gvmi, &cache)
				ref, refErr := selectTagFormatLegacy(&ctx, match, 4, gvmi)
				if err != nil || refErr != nil || got != ref || binary.BigEndian.Uint16(got[4:6]) != ports[0] || binary.BigEndian.Uint16(got[6:8]) != ports[1] {
					t.Fatalf("IPv6=%t protocol=%d ports=%v tag=%x ref=%x errors=%v,%v", ipv6, proto, ports, got, ref, err, refErr)
				}
			}
		}
		got, err := selectTagFormat(&ctx, ethernet.PacketMatch(greMissFrame(false)), 4, gvmi, &cache)
		if err != nil || !allZero(got[4:8]) {
			t.Fatalf("non-IP retained ports: %x %v", got, err)
		}
	}
}
