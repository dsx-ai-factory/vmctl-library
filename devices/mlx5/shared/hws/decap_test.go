// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package hws_test

import (
	"bytes"
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/hws"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/protocol"
	"testing"
)

func TestVXLANDecapDescriptor(t *testing.T) {
	ctx := make([]byte, 128)
	binary.BigEndian.PutUint64(ctx, 1)
	ctx[16], ctx[18], ctx[19] = 2, 5, 9
	copy(ctx[32:], []byte{0x58, 0, 0x13, 0})
	for _, direction := range []byte{0, 1, 0xa, 0xb, 0xc} {
		if _, err := hws.DecodeSTC(direction, ctx); err != nil {
			t.Fatal(err)
		}
	}
	for _, at := range []int{17, 18, 20, 32, 33, 34, 35, 36, 47, 48, 127} {
		bad := bytes.Clone(ctx)
		bad[at] ^= 1
		if _, err := hws.DecodeSTC(0xc, bad); err == nil {
			t.Fatalf("accepted invalid decap byte %d", at)
		}
	}
}

func vxlanARP(t *testing.T) ([]byte, []byte) {
	t.Helper()
	frame := make([]byte, 42)
	binary.BigEndian.PutUint16(frame[12:], 0x0806)
	binary.BigEndian.PutUint16(frame[14:], 1)
	binary.BigEndian.PutUint16(frame[16:], 0x0800)
	frame[18], frame[19] = 6, 4
	binary.BigEndian.PutUint16(frame[20:], 1)
	header := make([]byte, 50)
	binary.BigEndian.PutUint16(header[12:], 0x0800)
	header[14], header[23], header[42] = 0x45, 17, 8
	binary.BigEndian.PutUint16(header[36:], 4789)
	packet := hws.Packet{Frame: frame, MaxFrame: 9700}
	if !packet.InsertHeader(&hws.HeaderInsert{Arguments: header}) {
		t.Fatal("test encapsulation")
	}
	return packet.Frame, frame
}

func TestVXLANDecapRoundTripReparseAndMetadata(t *testing.T) {
	outer, inner := vxlanARP(t)
	before := bytes.Clone(outer)
	for _, reparse := range []bool{false, true} {
		packet := hws.Packet{Frame: outer, MaxFrame: 9700}
		var match [512]byte
		if !packet.Refresh(&match) {
			t.Fatal("parse")
		}
		protocol.Set(match[384:], "fte_match_set_misc2", "metadata_reg_c_0", 0x1234)
		old := match
		if !packet.DecapVXLAN(reparse, &match) || !packet.Owned || !bytes.Equal(packet.Frame, inner) || !bytes.Equal(outer, before) {
			t.Fatal("decapsulation changed payload or borrowed outer frame")
		}
		if reparse {
			if protocol.Get(match[:], "fte_match_set_lyr_2_4", "ethertype") != 0x0806 || packet.EtherTypeAt != 12 {
				t.Fatal("inner Ethernet not reparsed")
			}
			if protocol.Get(match[384:], "fte_match_set_misc2", "metadata_reg_c_0") != 0x1234 {
				t.Fatal("ingress metadata changed")
			}
		} else if match != old {
			t.Fatal("IGNORE reparsed")
		}
	}
}

func TestVXLANDecapInvalidInputIsAtomic(t *testing.T) {
	outer, _ := vxlanARP(t)
	for _, at := range []int{12, 14, 16, 17, 20, 23, 36, 38, 39, 42, 43, 49} {
		bad := bytes.Clone(outer)
		bad[at] ^= 0xff
		packet := hws.Packet{Frame: bad, MaxFrame: 9700}
		var match [512]byte
		match[0] = 42
		old := match
		if packet.DecapVXLAN(true, &match) || packet.Owned || !bytes.Equal(packet.Frame, bad) || match != old {
			t.Fatalf("invalid outer byte %d accepted or mutated state", at)
		}
	}
	for n := 0; n < 64; n++ {
		packet := hws.Packet{Frame: outer[:n], MaxFrame: 9700}
		var match [512]byte
		if packet.DecapVXLAN(true, &match) || packet.Owned {
			t.Fatalf("truncation %d accepted", n)
		}
	}
	packet := hws.Packet{Frame: outer, MaxFrame: len(outer) - 1}
	var match [512]byte
	if packet.DecapVXLAN(true, &match) {
		t.Fatal("frame bound ignored")
	}
}
