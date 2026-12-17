// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package hws

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"testing"
)

func ipv6VXLANTemplate(t *testing.T) []byte {
	t.Helper()
	// Unchanged provider's T054 Raw-encap size=70, captured before support.
	b, err := hex.DecodeString("e222fcc3f147fede9964ff4d86dd60000000000011402001019201680222000000000000006420010192016802220000000000000065000012b50000ffff0800000000002a00")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestIPv6VXLANInsertion(t *testing.T) {
	inner := make([]byte, 14+40+9) // Odd-length ICMPv6 payload exercises checksum padding.
	binary.BigEndian.PutUint16(inner[12:], 0x86dd)
	inner[14], inner[20], inner[21], inner[54] = 0x60, 58, 64, 128
	binary.BigEndian.PutUint16(inner[18:], 9)
	for _, owned := range []bool{false, true} {
		for _, size := range []uint32{0, 70} {
			args := make([]byte, 64+70)
			copy(args[64:], ipv6VXLANTemplate(t))
			before := bytes.Clone(args)
			frame := make([]byte, len(inner), 256)
			copy(frame, inner)
			p := Packet{Frame: frame, Owned: owned, MaxFrame: 256}
			if !p.InsertHeader(&HeaderInsert{Arguments: args, Offset: 64, Size: size}) {
				t.Fatal("IPv6 VXLAN rejected")
			}
			if !bytes.Equal(p.Frame[70:], inner) || !bytes.Equal(args, before) || !owned && !bytes.Equal(frame, inner) {
				t.Fatal("payload, ARG or borrowed frame changed")
			}
			if binary.BigEndian.Uint16(p.Frame[18:]) != uint16(len(inner)+16) || binary.BigEndian.Uint16(p.Frame[58:]) != uint16(len(inner)+16) {
				t.Fatal("incorrect IPv6/UDP lengths")
			}
			if binary.BigEndian.Uint16(p.Frame[60:]) == 0 {
				t.Fatal("missing mandatory UDP checksum")
			}
			// Independent byte-wise sum over IPv6 pseudoheader and complete UDP datagram.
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
			if binary.BigEndian.Uint16(p.Frame[54:]) == 0 {
				t.Fatal("missing entropy")
			}
		}
	}
}

func TestIPv6VXLANInsertionBoundsAndDescriptor(t *testing.T) {
	var ctx [128]byte
	ctx[7], ctx[18], ctx[19], ctx[32], ctx[35] = 1, 6, 0xb, 0x48, 35
	if _, err := DecodeSTC(0xc, ctx[:]); err != nil {
		t.Fatalf("70-byte descriptor: %v", err)
	}
	inner := make([]byte, 42)
	binary.BigEndian.PutUint16(inner[12:], 0x806)
	binary.BigEndian.PutUint16(inner[14:], 1)
	binary.BigEndian.PutUint16(inner[16:], 0x800)
	inner[18], inner[19], inner[21] = 6, 4, 1
	for _, mutate := range []func([]byte) []byte{
		func(b []byte) []byte { return b[:69] },
		func(b []byte) []byte { b[12] = 8; return b },
		func(b []byte) []byte { b[14] = 0x40; return b },
		func(b []byte) []byte { b[20] = 0; return b }, // No extension traversal.
		func(b []byte) []byte { b[56] = 0; return b },
		func(b []byte) []byte { b[62] = 0; return b },
		func(b []byte) []byte { b[63] = 1; return b },
		func(b []byte) []byte { b[69] = 1; return b },
	} {
		p := Packet{Frame: bytes.Clone(inner), MaxFrame: 112}
		if p.InsertHeader(&HeaderInsert{Arguments: mutate(ipv6VXLANTemplate(t)), Size: 70}) || p.Owned || !bytes.Equal(p.Frame, inner) {
			t.Fatal("invalid template accepted or state changed")
		}
	}
	p := Packet{Frame: bytes.Clone(inner), MaxFrame: 111}
	if p.InsertHeader(&HeaderInsert{Arguments: ipv6VXLANTemplate(t), Size: 70}) || p.Owned || !bytes.Equal(p.Frame, inner) {
		t.Fatal("frame overflow accepted")
	}
}
