// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package hws

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"testing"
)

func geneveTLVTemplate(t *testing.T) []byte {
	t.Helper()
	h, err := hex.DecodeString("0200000492011687535af04008004500000000004000401100000707070707070708000017c1000000000240655800002a00ffff800100001234")
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestGeneveTLVInsertion(t *testing.T) {
	header := geneveTLVTemplate(t)
	inner := benchmarkUDPFrame(false)
	for _, owned := range []bool{false, true} {
		args := append(make([]byte, 64), header...)
		before := bytes.Clone(args)
		frame := make([]byte, len(inner), len(inner)+58)
		copy(frame, inner)
		p := Packet{Frame: frame, Owned: owned, MaxFrame: len(inner) + 58}
		if !p.InsertHeader(&HeaderInsert{Arguments: args, Offset: 64, Size: 58}) {
			t.Fatal("captured 58-byte Geneve TLV template rejected")
		}
		if !bytes.Equal(p.Frame[58:], inner) || !bytes.Equal(p.Frame[42:58], header[42:58]) || !bytes.Equal(args, before) {
			t.Fatal("inner frame, Geneve option, or arguments modified")
		}
		if binary.BigEndian.Uint16(p.Frame[16:]) != uint16(len(p.Frame)-14) || binary.BigEndian.Uint16(p.Frame[38:]) != uint16(len(p.Frame)-34) || checksum(p.Frame[14:34], 0) != 0 {
			t.Fatal("incorrect lengths/checksum")
		}
		if !owned && !bytes.Equal(frame, inner) {
			t.Fatal("borrowed inner modified")
		}
	}
}

func TestGeneveTLVDescriptor(t *testing.T) {
	var ctx [128]byte
	ctx[7], ctx[18], ctx[19] = 1, 6, 0xb
	ctx[32], ctx[35] = 0x48, 29
	if _, err := DecodeSTC(0xc, ctx[:]); err != nil {
		t.Fatalf("58-byte descriptor: %v", err)
	}
}

func TestGeneveTLVInsertionRejectsMalformedAtomically(t *testing.T) {
	for _, at := range []int{12, 14, 20, 23, 36, 42, 43, 44, 45, 49, 52, 53} {
		header := geneveTLVTemplate(t)
		header[at] ^= 0xff
		inner := benchmarkUDPFrame(false)
		before := bytes.Clone(inner)
		p := Packet{Frame: inner, Owned: true, MaxFrame: 9700}
		if p.InsertHeader(&HeaderInsert{Arguments: header, Size: 58}) || !bytes.Equal(p.Frame, before) {
			t.Fatalf("invalid template byte%d accepted or modified packet", at)
		}
	}
	for _, n := range []int{0, 49, 50, 57} {
		inner := benchmarkUDPFrame(false)
		p := Packet{Frame: inner, MaxFrame: 9700}
		if p.InsertHeader(&HeaderInsert{Arguments: geneveTLVTemplate(t)[:n], Size: 58}) {
			t.Fatalf("truncation%d accepted", n)
		}
	}
	inner := benchmarkUDPFrame(false)
	p := Packet{Frame: inner, MaxFrame: len(inner) + 57}
	if p.InsertHeader(&HeaderInsert{Arguments: geneveTLVTemplate(t), Size: 58}) {
		t.Fatal("frame bound ignored")
	}
}
