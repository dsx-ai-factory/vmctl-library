// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package model

import (
	"encoding/binary"
	"encoding/hex"
	"testing"
)

func TestCapturedNicoInnerPorts(t *testing.T) {
	// This OVS jumbo definer masks the inner source and destination ports.
	raw, err := hex.DecodeString("000000000000000000000000000000000000003d000000000000000000000000431a0a060402949300000005000000004d4f62630c1c2c2d00000000000000000000000000000000000000000000000000000000ffffffffffffffff000c0000ffff000000fffffffffffffff000fc00ffffffff101f00002010ffffffffffff")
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
	binary.BigEndian.PutUint16(f[34:], 0x5678) // Distinguish the outer UDP source.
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
		for _, protocol := range []byte{6, 17} {
			at := 84
			if family == 6 {
				at = 104
				f[70] = protocol
			} else if family == 4 {
				f[73] = protocol
			}
			binary.BigEndian.PutUint32(f[at:], 0xabcd1234)
			if protocol == 17 {
				binary.BigEndian.PutUint16(f[at+4:], uint16(len(f)-at))
			}
			match := packetMatch(f)
			for _, selectFn := range []func(*hwsLeaf, [512]byte, byte) ([44]byte, error){m.selectTagFormat, m.selectTagFormatLegacy} {
				tag, err := selectFn(def, match, 5)
				if err != nil {
					t.Fatal(err)
				}
				want := [4]byte{0xa0, 0, 0x10, 0}
				if family == 0 {
					want = [4]byte{}
				}
				if [4]byte(tag[12:16]) != want {
					t.Fatalf("family=%d protocol=%d got %x want %x", family, protocol, tag[12:16], want)
				}
				full := &hwsLeaf{context: def.context}
				binary.BigEndian.PutUint32(full.context[108:112], 0xffffffff)
				tag, err = selectFn(full, match, 5)
				if err != nil {
					t.Fatal(err)
				}
				ports := uint32(0xabcd1234)
				if family == 0 {
					ports = 0
				}
				if got := binary.BigEndian.Uint32(tag[12:16]); got != ports {
					t.Fatalf("family=%d protocol=%d full ports=%08x want %08x", family, protocol, got, ports)
				}
			}
		}
	}
}
