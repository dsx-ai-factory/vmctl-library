// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package model

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestWeaveCapturedMACRewrite(t *testing.T) {
	ops := [][8]byte{{0x10, 5, 0, 16}, {0x10, 4}, {0x10, 2, 0, 16}, {0x10, 1}}
	for _, op := range ops {
		if !validPatternOp(op) {
			t.Fatalf("reject %x", op)
		}
	}
	if !validPatternSequence(ops) {
		t.Fatal("sequence")
	}
	args := make([]byte, 32)
	for i, v := range []uint32{0x3344, 0x02001122, 0x7788, 0x02445566} {
		binary.BigEndian.PutUint32(args[i*8+4:], v)
	}
	for _, owned := range []bool{false, true} {
		for _, ether := range []uint16{0x800, 0x86dd, 0x806, 0x8100} {
			frame := bytes.Repeat([]byte{0xa5}, 96)
			binary.BigEndian.PutUint16(frame[12:], ether)
			before := bytes.Clone(frame)
			p := flowPacket{frame: frame, owned: owned}
			var match [512]byte
			if !(p.applyRewritePattern(&patternEdit{pattern: &hwsLeaf{pattern: ops}, argument: &hwsLeaf{argData: args}}, &match) == nil) {
				t.Fatal("MAC rewrite rejected")
			}
			want := []byte{2, 0, 0x11, 0x22, 0x33, 0x44, 2, 0x44, 0x55, 0x66, 0x77, 0x88}
			if !bytes.Equal(p.frame[:12], want) || !bytes.Equal(p.frame[12:], before[12:]) {
				t.Fatalf("rewrite %x", p.frame)
			}
			if !owned && !bytes.Equal(frame, before) {
				t.Fatal("borrowed source mutated")
			}
			if !bytes.Equal(match[:6], want[6:]) || !bytes.Equal(match[8:14], want[:6]) {
				t.Fatalf("match %x", match[:16])
			}
		}
	}
	// Runtime ARG changes must be consumed, not cached from pattern creation.
	binary.BigEndian.PutUint32(args[4:], 0)
	p := flowPacket{frame: make([]byte, 14)}
	var match [512]byte
	if !(p.applyRewritePattern(&patternEdit{pattern: &hwsLeaf{pattern: ops}, argument: &hwsLeaf{argData: args}}, &match) == nil) || binary.BigEndian.Uint16(p.frame[4:]) != 0 {
		t.Fatal("zero runtime operand")
	}
	// An invalid TTL after valid MACs must discard packet and metadata edits.
	ops = append(ops, [8]byte{0x20, 0xa, 0, 8})
	args = append(args, make([]byte, 8)...)
	p = flowPacket{frame: bytes.Repeat([]byte{0xaa}, 14), owned: true}
	before := bytes.Clone(p.frame)
	original := match
	if (p.applyRewritePattern(&patternEdit{pattern: &hwsLeaf{pattern: ops}, argument: &hwsLeaf{argData: args}}, &match) == nil) || !bytes.Equal(p.frame, before) || match != original {
		t.Fatal("partial commit")
	}
}
func TestWeaveInlineTTLAndBounds(t *testing.T) {
	var param [16]byte
	copy(param[:], []byte{0x10, 0xa, 0, 8, 0xff, 0xff, 0xff, 0xff})
	op, ok := inlinePacketSet(param[:])
	if !ok || op != [8]byte{0x10, 0xa, 0, 8} {
		t.Fatal("inline template")
	}
	param[8] = 1
	if _, ok := inlinePacketSet(param[:]); ok {
		t.Fatal("reserved accepted")
	}
	for _, op := range [][8]byte{{0x10, 5, 0, 0}, {0x10, 1, 31, 2}, {0x20, 0xa, 0, 7}} {
		if validPatternOp(op) {
			t.Fatalf("invalid %x", op)
		}
	}
	frame := make([]byte, 42)
	binary.BigEndian.PutUint16(frame[12:], 0x800)
	frame[14] = 0x45
	binary.BigEndian.PutUint16(frame[16:], 28)
	frame[22] = 64
	frame[23] = 17
	binary.BigEndian.PutUint16(frame[38:], 8)
	ops := [][8]byte{{0x10, 5, 0, 16}, {0x20, 0xa, 0, 8}}
	args := make([]byte, 16)
	args[15] = 255
	p := flowPacket{frame: frame}
	var match [512]byte
	if !(p.applyRewritePattern(&patternEdit{pattern: &hwsLeaf{pattern: ops}, argument: &hwsLeaf{argData: args}}, &match) == nil) || p.frame[22] != 63 || binary.BigEndian.Uint16(p.frame[24:]) != 0x100 {
		t.Fatalf("TTL checksum %x", p.frame)
	}
	before := bytes.Clone(p.frame)
	original := match
	if (p.applyRewritePattern(&patternEdit{pattern: &hwsLeaf{pattern: ops}, argument: &hwsLeaf{argData: args[:15]}}, &match) == nil) || !bytes.Equal(p.frame, before) || match != original {
		t.Fatal("short ARG")
	}
}
