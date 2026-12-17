// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package hws

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"testing"
)

// Captured from the unmodified IPv6 CT suffix UDP pipe, including metadata.
func capturedIPv6CT(proto byte) *PatternEdit {
	ops := [][8]byte{{0x10, 0x53, 0, 0}, {0x10, 0x54, 24, 8}, {0x10, 0x57, 0, 0},
		{0x10, 0xd, 0, 0}, {0x10, 0xe, 0, 0}, {0x10, 0xf, 0, 0}, {0x10, 0x10, 0, 0},
		{0x10, 0x11, 0, 0}, {0x10, 0x12, 0, 0}, {0x10, 0x13, 0, 0}, {0x10, 0x14, 0, 0},
		{0x10, 0xb, 0, 16}, {0x10, 0xc, 0, 16}}
	if proto == 6 {
		ops[11][1], ops[12][1] = 8, 9
	}
	args := make([]byte, len(ops)*8)
	for i, v := range []uint32{0xa2, 0x6a, 0x12345678, 0x20010db8, 1, 2, 3, 0x20010db8, 4, 5, 6, 44000, 5201} {
		binary.BigEndian.PutUint32(args[i*8+4:], v)
	}
	return &PatternEdit{Operations: ops, Arguments: args}
}

// Independent complete IPv6 pseudoheader checksum, including the checksum field.
func ipv6CTSum(f []byte, ip int) uint16 {
	n := int(binary.BigEndian.Uint16(f[ip+4:]))
	b := append([]byte(nil), f[ip+8:ip+40]...)
	b = append(b, byte(n>>24), byte(n>>16), byte(n>>8), byte(n), 0, 0, 0, f[ip+6])
	b = append(b, f[ip+40:ip+40+n]...)
	var sum uint32
	for len(b) >= 2 {
		sum += uint32(binary.BigEndian.Uint16(b))
		b = b[2:]
	}
	if len(b) > 0 {
		sum += uint32(b[0]) << 8
	}
	for sum>>16 != 0 {
		sum = (sum & 0xffff) + (sum >> 16)
	}
	return ^uint16(sum)
}
func ipv6CTFrame(proto byte, vlan bool) ([]byte, int, int) {
	ip := 14
	if vlan {
		ip = 18
	}
	f := make([]byte, ip+40+40+7)
	binary.BigEndian.PutUint16(f[12:], 0x86dd)
	if vlan {
		binary.BigEndian.PutUint16(f[12:], 0x8100)
		binary.BigEndian.PutUint16(f[14:], 37)
		binary.BigEndian.PutUint16(f[16:], 0x86dd)
	}
	f[ip] = 0x60
	binary.BigEndian.PutUint16(f[ip+4:], 40)
	f[ip+6], f[ip+7] = proto, 64
	copy(f[ip+8:ip+40], []byte{0x20, 1, 0xd, 0xb8, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 1, 0x20, 1, 0xd, 0xb8, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 2})
	l4 := ip + 40
	binary.BigEndian.PutUint16(f[l4:], 41000)
	binary.BigEndian.PutUint16(f[l4+2:], 5202)
	cs := l4 + 16
	if proto == 6 {
		f[l4+12], f[l4+13] = 0x60, 0x18
	} else {
		cs = l4 + 6
		binary.BigEndian.PutUint16(f[l4+4:], 40)
	}
	for i := l4 + 24; i < l4+40; i++ {
		f[i] = byte(i)
	}
	binary.BigEndian.PutUint16(f[cs:], ipv6CTSum(f, ip))
	return f, ip, cs
}
func TestCapturedIPv6CTRewrite(t *testing.T) {
	e := capturedIPv6CT(17)
	for _, a := range e.Operations {
		if !ValidPatternOp(a) {
			t.Fatalf("op rejected %x", a)
		}
	}
	if !ValidPatternSequence(e.Operations) {
		t.Fatal("captured IPv6 CT sequence rejected")
	}
	for _, proto := range []byte{6, 17} {
		e := capturedIPv6CT(proto)
		if !ValidPatternSequence(e.Operations) {
			t.Fatalf("captured proto%d sequence rejected", proto)
		}
		for _, owned := range []bool{false, true} {
			for _, vlan := range []bool{false, true} {
				for _, corrupt := range []bool{false, true} {
					t.Run(fmt.Sprintf("proto%d/owned%v/vlan%v/corrupt%v", proto, owned, vlan, corrupt), func(t *testing.T) {
						f, ip, cs := ipv6CTFrame(proto, vlan)
						if corrupt {
							f[cs] ^= 0x35
						}
						residual := ipv6CTSum(f, ip)
						original := bytes.Clone(f)
						args := bytes.Clone(e.Arguments)
						m := packetMatch(f)
						binary.BigEndian.PutUint32(m[224:], 0x00123456)
						before := m
						p := Packet{Frame: f, Owned: owned, MaxFrame: 2048}
						if !p.ApplyPattern(e, &m) {
							t.Fatal("rewrite rejected")
						}
						expected := bytes.Clone(original)
						for i := 0; i < 8; i++ {
							copy(expected[ip+8+i*4:], e.Arguments[(i+3)*8+4:(i+3)*8+8])
						}
						binary.BigEndian.PutUint16(expected[ip+40:], 44000)
						binary.BigEndian.PutUint16(expected[ip+42:], 5201)
						copy(expected[cs:cs+2], p.Frame[cs:cs+2])
						if !bytes.Equal(expected, p.Frame) {
							t.Fatal("unrelated frame bytes changed")
						}
						if got := ipv6CTSum(p.Frame, ip); got != residual {
							t.Fatalf("checksum residual got %x want %x", got, residual)
						}
						want := packetMatch(p.Frame)
						binary.BigEndian.PutUint32(want[228:], 0xa2)
						binary.BigEndian.PutUint32(want[224:], 0x6a123456)
						binary.BigEndian.PutUint32(want[212:], 0x12345678)
						if m != want || m == before {
							t.Fatal("wrong parsed fields or metadata")
						}
						if !owned && !bytes.Equal(f, original) {
							t.Fatal("borrowed frame mutated")
						}
						if !bytes.Equal(args, e.Arguments) {
							t.Fatal("ARG mutated")
						}
					})
				}
			}
		}
	}
}
func TestIPv6CTRewriteRejectsAtomically(t *testing.T) {
	for _, kind := range []string{"truncated", "extension", "fragment", "tcp-offset", "udp-length", "udp-zero", "short-arg", "max-frame", "ipv4"} {
		for _, owned := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/owned%v", kind, owned), func(t *testing.T) {
				proto := byte(6)
				if kind == "udp-length" || kind == "udp-zero" {
					proto = 17
				}
				f, ip, cs := ipv6CTFrame(proto, false)
				e := capturedIPv6CT(proto)
				limit := 2048
				switch kind {
				case "truncated":
					f = f[:ip+50]
				case "extension":
					f[ip+6] = 0
				case "fragment":
					f[ip+6] = 44
				case "tcp-offset":
					f[ip+40+12] = 0xf0
				case "udp-length":
					binary.BigEndian.PutUint16(f[ip+44:], 41)
				case "udp-zero":
					binary.BigEndian.PutUint16(f[cs:], 0)
				case "short-arg":
					e.Arguments = e.Arguments[:len(e.Arguments)-1]
				case "max-frame":
					limit = len(f) - 1
				case "ipv4":
					binary.BigEndian.PutUint16(f[12:], 0x800)
					f[ip] = 0x45
				}
				original := bytes.Clone(f)
				m := packetMatch(f)
				before := m
				p := Packet{Frame: f, Owned: owned, MaxFrame: limit}
				if p.ApplyPattern(e, &m) {
					t.Fatal("unsupported input accepted")
				}
				if m != before || p.Owned != owned || !bytes.Equal(p.Frame, original) || !bytes.Equal(f, original) {
					t.Fatal("failure published partial state")
				}
			})
		}
	}
	e := capturedIPv6CT(17)
	e.Operations[3][3] = 16
	if ValidPatternSequence(e.Operations) {
		t.Fatal("partial IPv6 word sequence accepted")
	}
}
