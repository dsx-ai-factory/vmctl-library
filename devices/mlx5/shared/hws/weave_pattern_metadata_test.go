// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package hws

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestWeaveCapturedMetadataPattern(t *testing.T) {
	ops := [][8]byte{{0x10, 0x52, 12, 20}, {0x10, 0x56, 0, 0}, {0x10, 0x54, 0, 24}}
	for _, op := range ops {
		if !validPatternOp(op) {
			t.Fatalf("rejected %x", op)
		}
	}
	if !validPatternSequence(ops) {
		t.Fatal("sequence")
	}
	args := make([]byte, 24)
	binary.BigEndian.PutUint32(args[4:], 0xabcde)
	binary.BigEndian.PutUint32(args[12:], 0x89abcdef)
	binary.BigEndian.PutUint32(args[20:], 0x123456)
	frame := bytes.Repeat([]byte{0xa5}, 96)
	p := Packet{Frame: frame}
	var match [512]byte
	binary.BigEndian.PutUint32(match[232:], 0x76543210)
	binary.BigEndian.PutUint32(match[224:], 0xffeeddcc)
	if !p.ApplyPattern(&PatternEdit{Operations: ops, Arguments: args}, &match) {
		t.Fatal("apply")
	}
	if binary.BigEndian.Uint32(match[232:]) != 0xabcde210 || binary.BigEndian.Uint32(match[216:]) != 0x89abcdef || binary.BigEndian.Uint32(match[224:]) != 0xff123456 || !bytes.Equal(p.Frame, frame) {
		t.Fatalf("bad metadata %x", match[208:240])
	}
	binary.BigEndian.PutUint32(args[12:], 0)
	if !p.ApplyPattern(&PatternEdit{Operations: ops, Arguments: args}, &match) || binary.BigEndian.Uint32(match[216:]) != 0 {
		t.Fatal("zero runtime operand")
	}
	original := match
	if p.ApplyPattern(&PatternEdit{Operations: ops, Arguments: args[:23]}, &match) || match != original || !bytes.Equal(p.Frame, frame) {
		t.Fatal("short ARG partial publish")
	}
}
func TestPatternAllMetadataRegisters(t *testing.T) {
	for f := uint16(0x51); f <= 0x58; f++ {
		op := [8]byte{0x10, byte(f), 4, 12}
		if !validPatternOp(op) || patternFieldWidth(f) != 32 || patternRegister(f) != 236-4*int(f-0x51) {
			t.Fatalf("mapping %x", f)
		}
		var match [512]byte
		args := []byte{0, 0, 0, 0, 0, 0, 0x0a, 0xbc}
		p := Packet{Frame: make([]byte, 14)}
		if !p.ApplyPattern(&PatternEdit{Operations: [][8]byte{op}, Arguments: args}, &match) || binary.BigEndian.Uint32(match[patternRegister(f):]) != 0xabc0 {
			t.Fatalf("SET %x", f)
		}
		copyOp := [8]byte{0x30, byte(f), 4, 12, 0, 0x51, 0, 0}
		if !validPatternOp(copyOp) {
			t.Fatalf("COPY %x", f)
		}
		if !p.ApplyPattern(&PatternEdit{Operations: [][8]byte{copyOp}, Arguments: make([]byte, 8)}, &match) || binary.BigEndian.Uint32(match[236:])&0xfff != 0xabc {
			t.Fatalf("COPY value %x", f)
		}
	}
	if validPatternOp([8]byte{0x10, 0x59}) || validPatternOp([8]byte{0x10, 0x52, 31, 2}) {
		t.Fatal("invalid register/width")
	}
}
