// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package hws

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func greMissFrame(ipv6 bool) []byte {
	ip, l4 := 14, 34
	if ipv6 {
		l4 = 54
	}
	frame := make([]byte, l4+8+42)
	if ipv6 {
		binary.BigEndian.PutUint16(frame[12:], 0x86dd)
		frame[ip], frame[ip+6], frame[ip+7] = 0x60, 47, 64
		binary.BigEndian.PutUint16(frame[ip+4:], uint16(len(frame)-l4))
		copy(frame[ip+20:ip+24], []byte{7, 7, 7, 7})
		copy(frame[ip+36:ip+40], []byte{7, 7, 7, 8})
	} else {
		binary.BigEndian.PutUint16(frame[12:], 0x800)
		frame[ip], frame[ip+8], frame[ip+9] = 0x45, 64, 47
		binary.BigEndian.PutUint16(frame[ip+2:], uint16(len(frame)-ip))
		binary.BigEndian.PutUint16(frame[ip+6:], 0x4000)
		copy(frame[ip+12:ip+16], []byte{7, 7, 7, 7})
		copy(frame[ip+16:ip+20], []byte{7, 7, 7, 8})
		binary.BigEndian.PutUint16(frame[ip+10:], checksum(frame[ip:l4], 0))
	}
	binary.BigEndian.PutUint16(frame[l4:], 0x2000)
	binary.BigEndian.PutUint16(frame[l4+2:], 0x6558)
	binary.BigEndian.PutUint32(frame[l4+4:], 42)
	inner := frame[l4+8:]
	binary.BigEndian.PutUint16(inner[12:], 0x806)
	binary.BigEndian.PutUint16(inner[14:], 1)
	binary.BigEndian.PutUint16(inner[16:], 0x800)
	inner[18], inner[19] = 6, 4
	binary.BigEndian.PutUint16(inner[20:], 1)
	return frame
}

func greMissTemplate() []byte {
	h := make([]byte, 50)
	binary.BigEndian.PutUint16(h[12:], 0x800)
	h[14], h[22], h[23] = 0x45, 64, 17
	binary.BigEndian.PutUint16(h[36:], 4789)
	h[42] = 8
	return h
}

func TestGREMissEncapsulation(t *testing.T) {
	for _, ipv6 := range []bool{false, true} {
		original := greMissFrame(ipv6)
		// DPDK tuple: dst16, src16, GRE protocol47, zero dst/src ports.
		// Both fixtures have the same tuple; the GRE key and payload are opaque.
		if got, ok := EncapEntropy(original); !ok || got != 0x313e {
			t.Fatalf("IPv6=%t entropy=%#x valid=%t, want0x313e", ipv6, got, ok)
		}
		for _, owned := range []bool{false, true} {
			input := bytes.Clone(original)
			args := greMissTemplate()
			beforeArgs := bytes.Clone(args)
			p := Packet{Frame: input, Owned: owned, MaxFrame: 200}
			if !p.InsertHeader(&HeaderInsert{Arguments: args, Size: 50}) {
				t.Fatalf("GRE miss insertion rejected IPv6=%t owned=%t", ipv6, owned)
			}
			if !bytes.Equal(p.Frame[50:], original) || !bytes.Equal(input, original) || !bytes.Equal(args, beforeArgs) {
				t.Fatal("GRE packet or template changed")
			}
			if binary.BigEndian.Uint16(p.Frame[34:]) != 0x313e || binary.BigEndian.Uint16(p.Frame[16:]) != uint16(len(p.Frame)-14) || binary.BigEndian.Uint16(p.Frame[38:]) != uint16(len(p.Frame)-34) || checksum(p.Frame[14:34], 0) != 0 || binary.BigEndian.Uint16(p.Frame[40:]) != 0 {
				t.Fatal("invalid miss wrapper entropy/length/checksum")
			}
		}
		at := 34
		if ipv6 {
			at = 54
		}
		unkeyed := append(bytes.Clone(original[:at+4]), original[at+8:]...)
		binary.BigEndian.PutUint16(unkeyed[at:], 0)
		if ipv6 {
			binary.BigEndian.PutUint16(unkeyed[18:], uint16(len(unkeyed)-54))
		} else {
			binary.BigEndian.PutUint16(unkeyed[16:], uint16(len(unkeyed)-14))
		}
		if got, ok := EncapEntropy(unkeyed); !ok || got != 0x313e {
			t.Fatal("unkeyed GRE entropy differs")
		}
		changed := bytes.Clone(original)
		binary.BigEndian.PutUint32(changed[at+4:], 1234)
		changed[len(changed)-1] = 99
		if got, ok := EncapEntropy(changed); !ok || got != 0x313e {
			t.Fatal("key or inner payload entered entropy tuple")
		}
	}
}

func TestGREMissMalformedIsAtomic(t *testing.T) {
	cases := []struct {
		name   string
		mutate func([]byte) []byte
	}{
		{"version", func(b []byte) []byte { b[35] = 1; return b }},
		{"routing", func(b []byte) []byte { b[34] |= 0x40; return b }},
		{"checksum", func(b []byte) []byte { b[34] |= 0x80; return b }},
		{"sequence", func(b []byte) []byte { b[34] |= 0x10; return b }},
		{"protocol", func(b []byte) []byte { b[36] = 8; b[37] = 0; return b }},
		{"short-key", func(b []byte) []byte { binary.BigEndian.PutUint16(b[16:], 27); return b[:41] }},
		{"short-inner", func(b []byte) []byte { binary.BigEndian.PutUint16(b[16:], 41); return b[:55] }},
		{"fragment", func(b []byte) []byte { b[20] = 0x20; return b }},
		{"ip-length", func(b []byte) []byte { b[17]++; return b }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			input := c.mutate(greMissFrame(false))
			before := bytes.Clone(input)
			p := Packet{Frame: input, MaxFrame: 200}
			if p.InsertHeader(&HeaderInsert{Arguments: greMissTemplate(), Size: 50}) || p.Owned || !bytes.Equal(p.Frame, before) {
				t.Fatal("malformed or unsupported GRE accepted or mutated")
			}
		})
	}
}
