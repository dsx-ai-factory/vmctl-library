// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package hws

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestCapturedNATUDPPortFieldsOnTCP(t *testing.T) {
	// DOCA's CT NAT pattern uses OUT_UDP_SPORT/DPORT for both transport protocols.
	ops := [][8]byte{{0x10, 0x53, 0, 0}, {0x10, 0x54, 24, 8}, {0x10, 0x57, 0, 0}, {0x10, 0x15, 0, 0}, {0x10, 0x16, 0, 0}, {0x10, 0xb, 0, 16}, {0x10, 0xc, 0, 16}}
	args := make([]byte, len(ops)*8)
	for i, v := range []uint32{0xa2, 0x6a, 0x12345678, 0x01010108, 0x01010107, 44000, 5201} {
		binary.BigEndian.PutUint32(args[i*8+4:], v)
	}
	for _, proto := range []byte{6, 17} {
		for _, owned := range []bool{false, true} {
			frame := make([]byte, 82)
			binary.BigEndian.PutUint16(frame[12:], 0x800)
			frame[14] = 0x45
			binary.BigEndian.PutUint16(frame[16:], 68)
			frame[22], frame[23] = 64, proto
			copy(frame[26:34], []byte{1, 1, 1, 8, 1, 1, 1, 111})
			binary.BigEndian.PutUint16(frame[34:], 41000)
			binary.BigEndian.PutUint16(frame[36:], 5202)
			if proto == 6 {
				frame[46], frame[47] = 0x80, 0x18
				copy(frame[54:], []byte{1, 1, 8, 10})
			} else {
				binary.BigEndian.PutUint16(frame[38:], 48)
			}
			original := bytes.Clone(frame)
			p := Packet{Frame: frame, Owned: owned}
			var match [512]byte
			set(match[:], "fte_match_set_lyr_2_4", "ip_protocol", uint64(proto))
			if !p.ApplyPattern(&PatternEdit{Operations: ops, Arguments: args}, &match) {
				t.Fatalf("captured NAT rejected proto%d owned%v", proto, owned)
			}
			if binary.BigEndian.Uint32(p.Frame[30:]) != 0x01010107 || binary.BigEndian.Uint16(p.Frame[34:]) != 44000 || binary.BigEndian.Uint16(p.Frame[36:]) != 5201 {
				t.Fatalf("bad NAT bytes %x", p.Frame[:54])
			}
			source, dest := "udp_sport", "udp_dport"
			otherSource, otherDest := "tcp_sport", "tcp_dport"
			if proto == 6 {
				source, dest, otherSource, otherDest = otherSource, otherDest, source, dest
			}
			if get(match[:], "fte_match_set_lyr_2_4", source) != 44000 || get(match[:], "fte_match_set_lyr_2_4", dest) != 5201 || get(match[:], "fte_match_set_lyr_2_4", otherSource) != 0 || get(match[:], "fte_match_set_lyr_2_4", otherDest) != 0 {
				t.Fatal("wrong parsed transport fields")
			}
			if binary.BigEndian.Uint32(match[228:]) != 0xa2 || binary.BigEndian.Uint32(match[224:]) != 0x6a000000 || binary.BigEndian.Uint32(match[212:]) != 0x12345678 {
				t.Fatal("NAT metadata lost")
			}
			if !owned && !bytes.Equal(frame, original) {
				t.Fatal("borrowed input changed")
			}
		}
	}
}
