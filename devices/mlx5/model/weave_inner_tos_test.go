// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package model

import (
	"encoding/hex"
	"testing"
)

func TestWeaveCapturedInnerTrafficClass(t *testing.T) {
	raw, _ := hex.DecodeString("000000000000000000000000000000000000003d0000000000000000000000004013060500000091000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000ffffffffffffffff00ff0000101300000000ffff0000000000000000")
	var ctx [128]byte
	copy(ctx[:], raw)
	for _, family := range []uint64{0, 4, 6} {
		for _, tos := range []uint64{0, 3, 0x28, 0xab, 0xff} {
			var match [512]byte
			set(match[:], "fte_match_set_lyr_2_4", "ip_version", 4)
			set(match[:], "fte_match_set_lyr_2_4", "ip_dscp", 1)
			set(match[128:], "fte_match_set_lyr_2_4", "ip_version", family)
			set(match[128:], "fte_match_set_lyr_2_4", "ip_dscp", tos>>2)
			set(match[128:], "fte_match_set_lyr_2_4", "ip_ecn", tos&3)
			want := byte(tos)
			if family == 0 {
				want = 0
			}
			m := &Model{}
			def := &hwsLeaf{context: ctx}
			for _, format := range []byte{4, 5} {
				got, err := m.selectTagFormat(def, match, format)
				if err != nil || got[13] != want {
					t.Fatalf("family%d tos%x got%x err%v", family, tos, got, err)
				}
				legacy, err := m.selectTagFormatLegacy(def, match, format)
				if err != nil || legacy != got {
					t.Fatalf("legacy%x cached%x err%v", legacy, got, err)
				}
			}
		}
	}
}
