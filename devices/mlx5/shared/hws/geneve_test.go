// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package hws

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/NVIDIA/vmctl/devices/mlx5/shared/ethernet"
)

func geneveFrame() ([]byte, []byte) {
	inner := benchmarkUDPFrame(false)
	header := make([]byte, 50)
	binary.BigEndian.PutUint16(header[12:], 0x800)
	header[14], header[22], header[23] = 0x45, 64, 17
	binary.BigEndian.PutUint16(header[36:], 6081)
	binary.BigEndian.PutUint16(header[44:], 0x6558)
	header[48] = 42
	frame := append(bytes.Clone(header), inner...)
	binary.BigEndian.PutUint16(frame[16:], uint16(len(frame)-14))
	binary.BigEndian.PutUint16(frame[38:], uint16(len(frame)-34))
	return frame, inner
}

func TestGenevePlainInsertion(t *testing.T) {
	outer, inner := geneveFrame()
	args := bytes.Clone(outer[:50])
	before := bytes.Clone(args)
	p := Packet{Frame: inner, MaxFrame: 9700}
	if !p.InsertHeader(&HeaderInsert{Arguments: args, Size: 50}) {
		t.Fatal("plain Ethernet/IPv4/UDP/Geneve insertion rejected")
	}
	if !bytes.Equal(p.Frame[50:], inner) || !bytes.Equal(args, before) || checksum(p.Frame[14:34], 0) != 0 {
		t.Fatal("payload, arguments, or IPv4 checksum changed incorrectly")
	}
}

func TestGenevePlainInnerMatchAndDecap(t *testing.T) {
	outer, inner := geneveFrame()
	match := ethernet.PacketMatch(outer)
	parsed := ethernet.PacketMatchOuter(inner)
	if !bytes.Equal(match[128:192], parsed[:64]) || !bytes.Equal(match[400:408], outer[42:50]) {
		t.Fatal("Geneve inner tuple or raw tunnel header missing")
	}
	p := Packet{Frame: outer, MaxFrame: 9700}
	// HEADER_REMOVE uses packet-start through inner MAC, independently of
	// tunnel type; the historical API name predates Geneve support.
	if !p.DecapVXLAN(true, &match) || !bytes.Equal(p.Frame, inner) {
		t.Fatal("Geneve inner-MAC removal rejected")
	}
}

func TestGeneveMalformedDecapIsAtomic(t *testing.T) {
	outer, _ := geneveFrame()
	for _, at := range []int{14, 16, 20, 23, 36, 38, 42, 43, 44, 45, 49} {
		bad := bytes.Clone(outer)
		bad[at] ^= 0xff
		p := Packet{Frame: bad, MaxFrame: 9700}
		var match [512]byte
		if p.DecapVXLAN(true, &match) || p.Owned || !bytes.Equal(p.Frame, bad) {
			t.Fatalf("malformed Geneve byte %d accepted or modified", at)
		}
	}
}
