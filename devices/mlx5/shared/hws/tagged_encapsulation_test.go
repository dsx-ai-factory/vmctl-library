// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package hws

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"testing"
)

func TestTaggedVXLANDescriptor(t *testing.T) {
	var ctx [128]byte
	ctx[7], ctx[18], ctx[19] = 1, 6, 0xb
	ctx[32], ctx[35] = 0x48, 27
	if _, err := DecodeSTC(0xc, ctx[:]); err != nil {
		t.Fatalf("54-byte tagged VXLAN descriptor: %v", err)
	}
	for _, size := range []byte{0, 24, 26, 28, 32} {
		ctx[35] = size
		if _, err := DecodeSTC(0xc, ctx[:]); err == nil {
			t.Fatalf("unsupported header size %d accepted", size*2)
		}
	}
}

func TestTaggedVXLANInsertion(t *testing.T) {
	header, err := hex.DecodeString("020000049201c6b09e233b748100000508004500000000004000401100000707070707070708000012b5000000000800000000002a00")
	if err != nil {
		t.Fatal(err)
	}
	inner := make([]byte, 42)
	binary.BigEndian.PutUint16(inner[12:], 0x806)
	binary.BigEndian.PutUint16(inner[14:], 1)
	binary.BigEndian.PutUint16(inner[16:], 0x800)
	inner[18], inner[19] = 6, 4
	binary.BigEndian.PutUint16(inner[20:], 1)
	for _, owned := range []bool{false, true} {
		for _, tpid := range []uint16{0x8100, 0x88a8} {
			args := make([]byte, 64+54)
			copy(args[64:], header)
			binary.BigEndian.PutUint16(args[76:], tpid)
			beforeArgs := bytes.Clone(args)
			frame := make([]byte, len(inner), 160)
			copy(frame, inner)
			p := Packet{Frame: frame, Owned: owned, MaxFrame: 96}
			if !p.InsertHeader(&HeaderInsert{Arguments: args, Offset: 64}) {
				t.Fatalf("tagged insertion rejected owned%v TPID%x", owned, tpid)
			}
			if len(p.Frame) != 96 || !bytes.Equal(p.Frame[54:], inner) || !bytes.Equal(p.Frame[:18], args[64:82]) {
				t.Fatal("tag or inner packet changed")
			}
			if binary.BigEndian.Uint16(p.Frame[20:]) != 78 || binary.BigEndian.Uint16(p.Frame[42:]) != 58 || checksum(p.Frame[18:38], 0) != 0 || binary.BigEndian.Uint16(p.Frame[44:]) != 0 {
				t.Fatal("outer lengths/checksum wrong")
			}
			if !owned && !bytes.Equal(frame, inner) || !bytes.Equal(args, beforeArgs) {
				t.Fatal("borrowed input or arguments changed")
			}
		}
	}
	for _, bound := range []int{0, 95} {
		p := Packet{Frame: bytes.Clone(inner), Owned: true, MaxFrame: bound}
		if p.InsertHeader(&HeaderInsert{Arguments: header}) || !bytes.Equal(p.Frame, inner) {
			t.Fatal("frame bound bypassed")
		}
	}
	for _, length := range []int{0, 13, 17, 53} {
		p := Packet{Frame: bytes.Clone(inner), Owned: true, MaxFrame: 96}
		if p.InsertHeader(&HeaderInsert{Arguments: header[:length]}) || !bytes.Equal(p.Frame, inner) {
			t.Fatal("truncated header accepted")
		}
	}
}

func TestTaggedVXLANRejectsMismatchedSizeAndHeaders(t *testing.T) {
	header := make([]byte, 54)
	binary.BigEndian.PutUint16(header[12:], 0x8100)
	binary.BigEndian.PutUint16(header[16:], 0x800)
	header[18], header[27], header[46] = 0x45, 17, 8
	inner := make([]byte, 42)
	binary.BigEndian.PutUint16(inner[12:], 0x806)
	binary.BigEndian.PutUint16(inner[14:], 1)
	binary.BigEndian.PutUint16(inner[16:], 0x800)
	inner[18], inner[19] = 6, 4
	binary.BigEndian.PutUint16(inner[20:], 1)
	for _, size := range []uint32{50, 52, 55, 0xffffffff} {
		p := Packet{Frame: bytes.Clone(inner), Owned: true, MaxFrame: 96}
		if p.InsertHeader(&HeaderInsert{Arguments: header, Size: size}) || !bytes.Equal(p.Frame, inner) {
			t.Fatalf("size%d accepted or mutated input", size)
		}
	}
	for _, edit := range []struct {
		at    int
		value byte
	}{{18, 0x46}, {27, 6}, {46, 0}, {53, 1}, {16, 0x81}} {
		bad := bytes.Clone(header)
		bad[edit.at] = edit.value
		p := Packet{Frame: bytes.Clone(inner), Owned: true, MaxFrame: 96}
		if p.InsertHeader(&HeaderInsert{Arguments: bad, Size: 54}) || !bytes.Equal(p.Frame, inner) {
			t.Fatal("invalid tagged template accepted or mutated input")
		}
	}
}
