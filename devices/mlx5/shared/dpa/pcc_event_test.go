// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"encoding/binary"
	"testing"
)

func TestPCCEventBounds(t *testing.T) {
	base := PCCEvent{Type: 2, QPN: 0xffffff, Port: 7, Plane: 31, VHCA: 0xabcd, Specific: [4]uint32{1, 2, 3, 4}}
	out, err := base.Encode()
	if err != nil || binary.BigEndian.Uint32(out[4:]) != 0xabcd0000 || binary.BigEndian.Uint32(out[40:]) != 4 {
		t.Fatal(out, err)
	}
	for _, field := range []string{"type", "qpn", "port", "plane"} {
		bad := base
		switch field {
		case "type":
			bad.Type = 255
		case "qpn":
			bad.QPN++
		case "port":
			bad.Port++
		case "plane":
			bad.Plane++
		}
		got, err := bad.Encode()
		if err != ErrRange || got != ([44]byte{}) {
			t.Fatal(field, got, err)
		}
	}
}
