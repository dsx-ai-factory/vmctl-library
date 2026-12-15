// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"encoding/hex"
	"testing"
)

func TestCapturedNicoInnerIP(t *testing.T) {
	raw, err := hex.DecodeString("000000000000000000000000000000000000003d000000000000000000000000430a06050302949300000004000000004f6263001c2c2d4e00000000000000000000000000000000000000000000000000000000ffffffff20000000000c0000ffff000000ffffffffffffffffffffff101f0000ffffffff10ffffffffffff00")
	if err != nil || len(raw) != 128 {
		t.Fatal(err, len(raw))
	}
	def := &hwsLeaf{owner: 2}
	copy(def.context[:], raw)
	m := &Model{}
	f := make([]byte, 124)
	binary.BigEndian.PutUint16(f[12:], 0x800)
	f[14] = 0x45
	f[22] = 64
	f[23] = 17
	binary.BigEndian.PutUint16(f[16:], 110)
	binary.BigEndian.PutUint16(f[36:], 4789)
	binary.BigEndian.PutUint16(f[38:], 90)
	f[42] = 8
	for _, family := range []byte{4, 6, 0} {
		clear(f[62:])
		if family == 4 {
			binary.BigEndian.PutUint16(f[62:], 0x800)
			f[64] = 0x45
			binary.BigEndian.PutUint16(f[66:], 60)
			f[72] = 62
			f[73] = 6
			f[96] = 0x50
		}
		if family == 6 {
			binary.BigEndian.PutUint16(f[62:], 0x86dd)
			f[64] = 0x60
			binary.BigEndian.PutUint16(f[68:], 20)
			f[70] = 6
			f[71] = 62
			f[116] = 0x50
		}
		match := packetMatch(f)
		for _, selectFn := range []func(*hwsLeaf, [512]byte, byte) ([44]byte, error){m.selectTagFormat, m.selectTagFormatLegacy} {
			tag, err := selectFn(def, match, 5)
			if err != nil {
				t.Fatal(err)
			}
			ttl, proto := byte(62), byte(6)
			if family == 0 {
				ttl, proto = 0, 0
			}
			if tag[27] != ttl || tag[28] != proto {
				t.Fatalf("family %d got %x, want %02x%02x", family, tag[27:29], ttl, proto)
			}
		}
	}
}
