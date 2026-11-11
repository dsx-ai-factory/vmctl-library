// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package model

import (
	"encoding/binary"
	"testing"
)

func TestHWSMatchSelectQueryOwnership(t *testing.T) {
	m, _ := sfManager(t)
	uid := steeringUID(t, m)
	in := make([]byte, 64)
	binary.BigEndian.PutUint16(in[2:], uid)
	in[23] = 5
	out := ownerStatus(t, m, 0xb31, in, 32, 0)
	if out[12] != 0x80 || out[16] != 24 || out[17] != 8 || out[19] != 156 {
		t.Fatalf("layout %x", out)
	}
	in[23] = 0
	ownerStatus(t, m, 0xb31, in, 32, 2)
	in[23] = 5
	in[24] = 1
	ownerStatus(t, m, 0xb31, in, 32, 3)
	in[24] = 0
	binary.BigEndian.PutUint16(in[2:], uid+100)
	ownerStatus(t, m, 0xb31, in, 32, 3)
}
