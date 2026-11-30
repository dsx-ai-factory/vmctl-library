// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"encoding/hex"
	"testing"
)

func TestPCCPortUpdateEncoding(t *testing.T) {
	for _, tc := range []struct {
		token uint16
		port  uint8
		speed uint32
		up    bool
		want  string
	}{
		{0, 0, 300, true, "0000110000000000000000000000000000000000000000002c01000021000000"},
		{0x1234, 1, 400, false, "3412110000000000000000000000000000000000010000009001000020000000"},
	} {
		got, err := EncodePCCPortUpdate(tc.token, tc.port, tc.speed, tc.up)
		if err != nil || hex.EncodeToString(got) != tc.want {
			t.Fatalf("port=%d up=%v packet=%x err=%v", tc.port, tc.up, got, err)
		}
	}
	for _, tc := range [][3]uint32{{1 << 14, 0, 300}, {0, 2, 300}, {0, 0, 0}} {
		if got, err := EncodePCCPortUpdate(uint16(tc[0]), uint8(tc[1]), tc[2], true); got != nil || err != ErrRange {
			t.Fatalf("invalid request %v packet=%x err=%v", tc, got, err)
		}
	}
}
