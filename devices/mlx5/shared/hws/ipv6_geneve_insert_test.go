// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package hws

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func ipv6GeneveTemplate(t *testing.T) []byte {
	t.Helper()
	b := ipv6VXLANTemplate(t)
	binary.BigEndian.PutUint16(b[56:], 6081)
	b[62], b[63] = 0, 0
	binary.BigEndian.PutUint16(b[64:], 0x6558)
	return b
}

func TestIPv6GeneveInsertion(t *testing.T) {
	inner := make([]byte, 14+40+9)
	binary.BigEndian.PutUint16(inner[12:], 0x86dd)
	inner[14], inner[20], inner[21], inner[54] = 0x60, 58, 64, 128
	binary.BigEndian.PutUint16(inner[18:], 9)
	for _, owned := range []bool{false, true} {
		for _, size := range []uint32{0, 70} {
			args := make([]byte, 64+70)
			copy(args[64:], ipv6GeneveTemplate(t))
			before := bytes.Clone(args)
			frame := make([]byte, len(inner), 256)
			copy(frame, inner)
			p := Packet{Frame: frame, Owned: owned, MaxFrame: 256}
			if !p.InsertHeader(&HeaderInsert{Arguments: args, Offset: 64, Size: size}) {
				t.Fatal("plain IPv6 Geneve rejected")
			}
			if !bytes.Equal(p.Frame[70:], inner) || !bytes.Equal(args, before) || !owned && !bytes.Equal(frame, inner) {
				t.Fatal("payload, ARG or borrowed frame changed")
			}
			if binary.BigEndian.Uint16(p.Frame[18:]) != uint16(len(inner)+16) || binary.BigEndian.Uint16(p.Frame[58:]) != uint16(len(inner)+16) || binary.BigEndian.Uint16(p.Frame[60:]) == 0 {
				t.Fatal("incorrect IPv6/UDP lengths or missing checksum")
			}
			if !bytes.Equal(p.Frame[62:70], before[64+62:64+70]) {
				t.Fatal("Geneve header changed")
			}
			pseudo := append(bytes.Clone(p.Frame[22:54]), 0, 0, p.Frame[58], p.Frame[59], 0, 0, 0, 17)
			pseudo = append(pseudo, p.Frame[54:]...)
			var sum uint32
			for i, b := range pseudo {
				if i%2 == 0 {
					sum += uint32(b) << 8
				} else {
					sum += uint32(b)
				}
			}
			for sum>>16 != 0 {
				sum = sum&65535 + sum>>16
			}
			if sum != 65535 {
				t.Fatalf("UDP checksum residual %x", sum)
			}
		}
	}
}

func TestIPv6GeneveInsertionRejectsUnsupportedShapes(t *testing.T) {
	inner := make([]byte, 42)
	binary.BigEndian.PutUint16(inner[12:], 0x806)
	binary.BigEndian.PutUint16(inner[14:], 1)
	binary.BigEndian.PutUint16(inner[16:], 0x800)
	inner[18], inner[19], inner[21] = 6, 4, 1
	for _, mutate := range []func([]byte){
		func(b []byte) { b[62] = 0x40 },                             // Version.
		func(b []byte) { b[62] = 2 },                                // Options need a larger descriptor.
		func(b []byte) { b[63] = 0x80 },                             // OAM.
		func(b []byte) { b[63] = 0x40 },                             // Critical without an option.
		func(b []byte) { b[64] = 8 },                                // Non-Ethernet payload.
		func(b []byte) { b[69] = 1 },                                // Reserved byte.
		func(b []byte) { binary.BigEndian.PutUint16(b[56:], 4789) }, // Geneve is not VXLAN.
		func(b []byte) { b[20] = 0 },                                // Extension headers.
	} {
		args := ipv6GeneveTemplate(t)
		mutate(args)
		p := Packet{Frame: bytes.Clone(inner), MaxFrame: 112}
		if p.InsertHeader(&HeaderInsert{Arguments: args, Size: 70}) || p.Owned || !bytes.Equal(p.Frame, inner) {
			t.Fatal("unsupported Geneve accepted or frame changed")
		}
	}
	// Complete ARP is a valid inner Ethernet payload at the exact frame bound.
	p := Packet{Frame: bytes.Clone(inner), MaxFrame: 112}
	if !p.InsertHeader(&HeaderInsert{Arguments: ipv6GeneveTemplate(t), Size: 70}) || !bytes.Equal(p.Frame[70:], inner) {
		t.Fatal("bounded ARP rejected")
	}
}
