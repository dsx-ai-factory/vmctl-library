// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package hws

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func taggedGREFrame(tpid uint16) []byte {
	base := greMissFrame(false)
	f := make([]byte, len(base)+4)
	copy(f[:12], base[:12])
	binary.BigEndian.PutUint16(f[12:], tpid)
	binary.BigEndian.PutUint16(f[14:], 0xa005)
	copy(f[16:], base[12:])
	return f
}

func TestTaggedGREInsertion(t *testing.T) {
	for _, tpid := range []uint16{0x8100, 0x88a8} {
		frame := taggedGREFrame(tpid)
		inner := bytes.Clone(frame[46:])
		args := make([]byte, 96)
		copy(args[16:], frame[:46])
		before := bytes.Clone(args)
		var ctx [128]byte
		ctx[7], ctx[18], ctx[19], ctx[32], ctx[35] = 1, 6, 0xb, 0x48, 23
		if _, err := DecodeSTC(0xc, ctx[:]); err != nil {
			t.Fatal(err)
		}
		p := Packet{Frame: bytes.Clone(inner), MaxFrame: len(frame)}
		if !p.InsertHeader(&HeaderInsert{Arguments: args, Offset: 16, Size: 46}) {
			t.Fatal("46-byte tagged keyed GRE rejected")
		}
		if !bytes.Equal(p.Frame, frame) || !bytes.Equal(args, before) || checksum(p.Frame[18:38], 0) != 0 || binary.BigEndian.Uint16(p.Frame[20:]) != uint16(len(frame)-18) {
			t.Fatal("tagged GRE header, key, payload or checksum changed")
		}
		var match [512]byte
		if !p.DecapVXLAN(true, &match) || !bytes.Equal(p.Frame, inner) {
			t.Fatal("tagged GRE decapsulation")
		}
	}
}

func TestTaggedGREInsertionRejectsMalformed(t *testing.T) {
	frame := taggedGREFrame(0x8100)
	for _, at := range []int{12, 16, 18, 24, 27, 38, 39, 40} {
		args := bytes.Clone(frame[:46])
		args[at] ^= 0xff
		before := bytes.Clone(args)
		inner := bytes.Clone(frame[46:])
		p := Packet{Frame: inner, MaxFrame: 200}
		if p.InsertHeader(&HeaderInsert{Arguments: args, Size: 46}) || p.Owned || !bytes.Equal(p.Frame, frame[46:]) || !bytes.Equal(args, before) {
			t.Fatalf("invalid byte%d accepted or mutated inputs", at)
		}
	}
	for _, edit := range []HeaderInsert{{Arguments: frame[:45], Size: 46}, {Arguments: frame[:46], Offset: 1, Size: 46}, {Arguments: frame[:46], Size: 44}} {
		inner := bytes.Clone(frame[46:])
		p := Packet{Frame: inner, MaxFrame: 200}
		if p.InsertHeader(&edit) || p.Owned || !bytes.Equal(p.Frame, inner) {
			t.Fatal("invalid ARG bounds accepted")
		}
	}
	p := Packet{Frame: bytes.Clone(frame[46:]), MaxFrame: len(frame) - 1}
	if p.InsertHeader(&HeaderInsert{Arguments: frame[:46], Size: 46}) || p.Owned {
		t.Fatal("frame overflow accepted")
	}
}
