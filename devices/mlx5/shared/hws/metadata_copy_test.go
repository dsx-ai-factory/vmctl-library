// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package hws

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"testing"
)

func metadataChecksum(b []byte) uint16 {
	var sum uint32
	for len(b) > 1 {
		sum += uint32(binary.BigEndian.Uint16(b))
		b = b[2:]
	}
	if len(b) > 0 {
		sum += uint32(b[0]) << 8
	}
	for sum>>16 != 0 {
		sum = (sum & 65535) + (sum >> 16)
	}
	return ^uint16(sum)
}

func TestMetadataCopyOrderingAndNOPPacket(t *testing.T) {
	// Exact five operations rejected during the DOCA 3.3 physical run.
	captured := [][8]byte{{0x30, 0x54, 24, 8, 0, 4, 8, 0}, {0x60}, {0x30, 0x55, 0, 16, 0, 4, 16, 0}, {0x30, 0x53, 0, 0, 0, 0x16, 0, 0}, {0x30, 0x57, 0, 0, 0, 0x15, 0, 0}}
	frame, _ := hex.DecodeString("00112233445566778899aabb080045ab003c1234400040113b9bc0000201c633640204d2162e00280766")
	for i := byte(0); i < 32; i++ {
		frame = append(frame, i)
	}
	var match [512]byte
	binary.BigEndian.PutUint32(match[224:], 0xab123456)
	binary.BigEndian.PutUint32(match[220:], 0x8765cdef)
	binary.BigEndian.PutUint32(match[228:], 0x0a000002)
	binary.BigEndian.PutUint32(match[212:], 0x0a000001)
	expected := bytes.Clone(frame)
	copy(expected[:3], []byte{0xcd, 0xef, 0xab})
	binary.BigEndian.PutUint32(expected[26:], 0x0a000001)
	binary.BigEndian.PutUint32(expected[30:], 0x0a000002)
	clear(expected[24:26])
	binary.BigEndian.PutUint16(expected[24:], metadataChecksum(expected[14:34]))
	clear(expected[40:42])
	pseudo := append(bytes.Clone(expected[26:34]), 0, 17, 0, 40)
	pseudo = append(pseudo, expected[34:]...)
	binary.BigEndian.PutUint16(expected[40:], metadataChecksum(pseudo))
	check := func(ops [][8]byte) {
		t.Helper()
		if !validPatternSequence(ops) {
			t.Fatalf("sequence rejected: %x", ops)
		}
		p := Packet{Frame: frame, MaxFrame: 65535}
		next := match
		if !p.ApplyPattern(&PatternEdit{Operations: ops, Arguments: bytes.Repeat([]byte{0xa5}, len(ops)*8)}, &next) {
			t.Fatal("packet rejected")
		}
		if !bytes.Equal(p.Frame, expected) || !bytes.Equal(next[208:240], match[208:240]) {
			t.Fatalf("packet or registers differ: %x", p.Frame)
		}
	}
	check(captured)
	// All independent copy orders, with NOP at every insertion position.
	var permute func([][8]byte, int)
	permute = func(ops [][8]byte, start int) {
		if start == len(ops) {
			for pos := 0; pos <= len(ops); pos++ {
				padded := append([][8]byte{}, ops[:pos]...)
				padded = append(padded, [8]byte{0x60})
				padded = append(padded, ops[pos:]...)
				check(padded)
			}
			return
		}
		for i := start; i < len(ops); i++ {
			ops[start], ops[i] = ops[i], ops[start]
			permute(ops, start+1)
			ops[start], ops[i] = ops[i], ops[start]
		}
	}
	permute(append([][8]byte{}, metadataCopyOps...), 0)
	for i := range captured {
		bad := append([][8]byte{}, captured...)
		bad[i][7] ^= 1
		if validPatternSequence(bad) {
			t.Fatalf("malformed op accepted %d", i)
		}
	}
	for i := range metadataCopyOps {
		missing := append([][8]byte{}, metadataCopyOps[:i]...)
		missing = append(missing, metadataCopyOps[i+1:]...)
		if validPatternSequence(missing) {
			t.Fatal("missing copy accepted")
		}
		duplicate := append(append([][8]byte{}, metadataCopyOps...), metadataCopyOps[i])
		if validPatternSequence(duplicate) {
			t.Fatal("duplicate accepted")
		}
	}
}
