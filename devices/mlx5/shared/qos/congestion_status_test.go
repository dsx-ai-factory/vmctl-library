// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package qos

import (
	"encoding/binary"
	"testing"
)

func TestCongestionStatusPriorityIsolationAndValidation(t *testing.T) {
	p := NewPort()
	out := make([]byte, 16)
	request := func(op uint16, priority, protocol byte) []byte {
		in := make([]byte, 16)
		binary.BigEndian.PutUint16(in, op)
		in[11] = priority<<4 | protocol
		return in
	}
	for _, protocol := range []byte{1, 2} {
		for priority := byte(0); priority < 8; priority++ {
			in := request(0x823, priority, protocol)
			in[12] = 0x80
			if p.Congestion(0x823, in, out) != 0 {
				t.Fatal("enable")
			}
			query := request(0x822, priority, protocol)
			if p.Congestion(0x822, query, out) != 0 || out[12] != 0x80 {
				t.Fatal("readback")
			}
			before := p
			for _, offset := range []int{2, 4, 8, 13, 15} {
				bad := append([]byte(nil), in...)
				bad[offset] = 1
				if p.Congestion(0x823, bad, out) == 0 || p != before {
					t.Fatal("reserved mutation", offset)
				}
			}
			bad := append([]byte(nil), in...)
			bad[12] |= 0x40
			if p.Congestion(0x823, bad, out) == 0 || p != before {
				t.Fatal("tag policy accepted")
			}
		}
	}
	if p.RPEnabled != 255 || p.NPEnabled != 255 {
		t.Fatal("missing priorities")
	}
	in := request(0x823, 3, 1)
	if p.Congestion(0x823, in, out) != 0 || p.RPEnabled != 247 || p.NPEnabled != 255 {
		t.Fatal("disable isolation")
	}
	before := p
	for _, pair := range [][2]byte{{8, 1}, {0, 0}, {0, 3}} {
		if p.Congestion(0x823, request(0x823, pair[0], pair[1]), out) == 0 || p != before {
			t.Fatal("invalid selector")
		}
	}
}
