// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package functioncontrol

import (
	"encoding/binary"
	"testing"
)

func TestInventoryWireAndValidation(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		out := make([]byte, 128)
		if !QueryInventory(make([]byte, 16), out, true, Inventory{enabled, 7, 64}) {
			t.Fatal("query rejected")
		}
		disabled := byte(1)
		if enabled {
			disabled = 0
		}
		if out[17] != disabled || binary.BigEndian.Uint16(out[18:]) != 7 || binary.BigEndian.Uint16(out[20:]) != 64 {
			t.Fatalf("wrong host context: %x", out)
		}
	}
	for _, tc := range []struct {
		name      string
		in, out   int
		supported bool
		bad       int
		status    byte
	}{
		{"short input", 15, 128, true, -1, 0x50},
		{"oversized input", 17, 128, true, -1, 0x50},
		{"short output", 16, 127, true, -1, 0x51},
		{"host denied", 16, 128, false, -1, 2},
		{"modifier", 16, 128, true, 7, 3},
		{"reserved", 16, 128, true, 15, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in, out := make([]byte, tc.in), make([]byte, tc.out)
			if tc.bad >= 0 {
				in[tc.bad] = 1
			}
			if QueryInventory(in, out, tc.supported, Inventory{true, 7, 64}) || out[0] != tc.status {
				t.Fatalf("query result %x", out)
			}
			for _, b := range out[1:] {
				if b != 0 {
					t.Fatal("failed query exposed inventory")
				}
			}
		})
	}
}
