// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package model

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
	p := flowPacket{frame: frame}
	var match [512]byte
	binary.BigEndian.PutUint32(match[232:], 0x76543210)
	binary.BigEndian.PutUint32(match[224:], 0xffeeddcc)
	if !p.applyPattern(&patternEdit{pattern: &hwsLeaf{pattern: ops}, argument: &hwsLeaf{argData: args}}, &match) {
		t.Fatal("apply")
	}
	if binary.BigEndian.Uint32(match[232:]) != 0xabcde210 || binary.BigEndian.Uint32(match[216:]) != 0x89abcdef || binary.BigEndian.Uint32(match[224:]) != 0xff123456 || !bytes.Equal(p.frame, frame) {
		t.Fatalf("bad metadata %x", match[208:240])
	}
	binary.BigEndian.PutUint32(args[12:], 0)
	if !p.applyPattern(&patternEdit{pattern: &hwsLeaf{pattern: ops}, argument: &hwsLeaf{argData: args}}, &match) || binary.BigEndian.Uint32(match[216:]) != 0 {
		t.Fatal("zero runtime operand")
	}
	original := match
	if p.applyPattern(&patternEdit{pattern: &hwsLeaf{pattern: ops}, argument: &hwsLeaf{argData: args[:23]}}, &match) || match != original || !bytes.Equal(p.frame, frame) {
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
		p := flowPacket{frame: make([]byte, 14)}
		if !p.applyPattern(&patternEdit{pattern: &hwsLeaf{pattern: [][8]byte{op}}, argument: &hwsLeaf{argData: args}}, &match) || binary.BigEndian.Uint32(match[patternRegister(f):]) != 0xabc0 {
			t.Fatalf("SET %x", f)
		}
		copyOp := [8]byte{0x30, byte(f), 4, 12, 0, 0x51, 0, 0}
		if !validPatternOp(copyOp) {
			t.Fatalf("COPY %x", f)
		}
		if !p.applyPattern(&patternEdit{pattern: &hwsLeaf{pattern: [][8]byte{copyOp}}, argument: &hwsLeaf{argData: make([]byte, 8)}}, &match) || binary.BigEndian.Uint32(match[236:])&0xfff != 0xabc {
			t.Fatalf("COPY value %x", f)
		}
	}
	if validPatternOp([8]byte{0x10, 0x59}) || validPatternOp([8]byte{0x10, 0x52, 31, 2}) {
		t.Fatal("invalid register/width")
	}
}

// The live command was a padded 560-byte CREATE_GENERAL_OBJECT, not an inline STC.
func TestWeaveCapturedMetadataPatternCommand(t *testing.T) {
	m, _ := sfManager(t)
	uid := steeringUID(t, m)
	request := hwsRequest(uid, hwsPattern, 0, 560)
	request[32] = 3
	copy(request[48:], []byte{0x10, 0x52, 12, 20, 0, 0, 0, 0, 0x10, 0x56, 0, 0, 0, 0, 0, 0, 0x10, 0x54, 0, 24, 0, 0, 0, 0})
	id := mustCommand(t, m, 0xa00, request)
	leaf := m.hwsLeaves[resourceKey{hwsPattern, id}]
	if leaf == nil || len(leaf.pattern) != 3 {
		t.Fatal("captured pattern not retained")
	}
	mustCommand(t, m, 0xa03, hwsRequest(uid, hwsPattern, id, 16))
	request[50] = 31 // C1 length20 extends beyond its 32-bit register.
	ownerStatus(t, m, 0xa00, request, 16, 3)
}
