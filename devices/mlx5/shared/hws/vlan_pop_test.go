// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package hws_test

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/NVIDIA/vmctl/devices/mlx5/shared/hws"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/protocol"
)

func TestVLANRemoveWordsDescriptors(t *testing.T) {
	for _, words := range []byte{2, 4} {
		ctx := make([]byte, 128)
		binary.BigEndian.PutUint64(ctx, 1)
		ctx[16], ctx[18], ctx[19] = 2, 5, 8
		copy(ctx[32:], []byte{0x70, 2, 0, words})
		for _, direction := range []byte{0, 1, 0xa, 0xb, 0xc} {
			if _, err := hws.DecodeSTC(direction, ctx); err != nil {
				t.Fatal(err)
			}
		}
		for _, at := range []int{17, 18, 20, 32, 33, 34, 35, 36, 47, 48, 127} {
			bad := bytes.Clone(ctx)
			bad[at] ^= 1
			if _, err := hws.DecodeSTC(0xc, bad); err == nil {
				t.Fatalf("accepted invalid byte %d", at)
			}
		}
	}
}

func TestPopVLANBytesReparseAndBorrowedFrame(t *testing.T) {
	plain := make([]byte, 60)
	for i := range plain {
		plain[i] = byte(i)
	}
	binary.BigEndian.PutUint16(plain[12:], 0x0800)
	for _, tags := range []byte{1, 2} {
		frame := append(bytes.Clone(plain[:12]), 0x88, 0xa8, 0, 7)
		if tags == 2 {
			frame = append(frame, 0x81, 0, 0, 9)
		}
		frame = append(frame, plain[12:]...)
		before := bytes.Clone(frame)
		for _, reparse := range []bool{false, true} {
			packet := hws.Packet{Frame: frame, MaxFrame: 9700}
			var match [512]byte
			if !packet.Refresh(&match) {
				t.Fatal("initial parse")
			}
			oldMatch := match
			oldAt := packet.EtherTypeAt
			protocol.Set(match[384:], "fte_match_set_misc2", "metadata_reg_c_0", 0x1234)
			oldMatch = match
			if !packet.PopVLAN(tags, reparse, &match) || !bytes.Equal(packet.Frame, plain) || !packet.Owned {
				t.Fatal("wrong VLAN removal")
			}
			if !bytes.Equal(frame, before) {
				t.Fatal("borrowed input mutated")
			}
			if reparse {
				if packet.EtherTypeAt != 12 || protocol.Get(match[:], "fte_match_set_lyr_2_4", "ethertype") != 0x0800 {
					t.Fatal("headers not reparsed")
				}
				if protocol.Get(match[384:], "fte_match_set_misc2", "metadata_reg_c_0") != 0x1234 {
					t.Fatal("metadata changed")
				}
			} else if match != oldMatch || packet.EtherTypeAt != oldAt {
				t.Fatal("IGNORE reparsed")
			}
		}
	}
}

func TestPopVLANRejectsIncompleteEditWithoutMutation(t *testing.T) {
	for _, tc := range []struct {
		tags  byte
		frame []byte
	}{
		{0, make([]byte, 60)}, {3, make([]byte, 60)}, {1, make([]byte, 17)},
		{1, make([]byte, 60)}, {2, append(append(make([]byte, 12), 0x81, 0, 0, 1), make([]byte, 46)...)},
	} {
		packet := hws.Packet{Frame: bytes.Clone(tc.frame), MaxFrame: 9700}
		var match [512]byte
		match[0] = 7
		old := match
		if packet.PopVLAN(tc.tags, true, &match) || !bytes.Equal(packet.Frame, tc.frame) || packet.Owned || match != old {
			t.Fatal("invalid edit succeeded or mutated state")
		}
	}
}

func TestInlineVLANInsertDescriptor(t *testing.T) {
	ctx := make([]byte, 128)
	binary.BigEndian.PutUint64(ctx, 1)
	ctx[16], ctx[18], ctx[19] = 2, 6, 0x0b
	copy(ctx[32:], []byte{0x44, 0, 6, 2})
	if _, err := hws.DecodeSTC(0xc, ctx); err != nil {
		t.Fatal(err)
	}
	for _, at := range []int{17, 18, 20, 32, 33, 34, 35, 36, 39, 40, 47, 48, 127} {
		bad := bytes.Clone(ctx)
		bad[at] ^= 1
		if _, err := hws.DecodeSTC(0xc, bad); err == nil {
			t.Fatalf("accepted invalid inline insertion byte %d", at)
		}
	}
}

func TestPushVLANReparseBoundsAndBorrowedFrame(t *testing.T) {
	plain := make([]byte, 60)
	binary.BigEndian.PutUint16(plain[12:], 0x0800)
	for _, reparse := range []bool{false, true} {
		for _, header := range []uint32{0x81000007, 0x88a80009} {
			packet := hws.Packet{Frame: plain, MaxFrame: 9700}
			var match [512]byte
			if !packet.Refresh(&match) {
				t.Fatal("initial parse")
			}
			old := match
			if !packet.PushVLAN(header, reparse, &match) || !packet.Owned || len(packet.Frame) != 64 || binary.BigEndian.Uint32(packet.Frame[12:16]) != header || !bytes.Equal(packet.Frame[16:], plain[12:]) || binary.BigEndian.Uint16(plain[12:]) != 0x0800 {
				t.Fatal("incorrect insertion or borrowed input mutation")
			}
			if reparse {
				if packet.EtherTypeAt != 16 || protocol.Get(match[:], "fte_match_set_lyr_2_4", "first_vid") != uint64(header&0xfff) {
					t.Fatal("VLAN metadata not reparsed")
				}
			} else if match != old || packet.EtherTypeAt != 12 {
				t.Fatal("IGNORE reparsed insertion")
			}
		}
	}
	for _, tc := range []struct {
		header uint32
		bound  int
	}{{0, 9700}, {0x08000001, 9700}, {0x81000fff, 9700}, {0x81000007, 63}, {0x81000007, 59}} {
		packet := hws.Packet{Frame: plain, MaxFrame: tc.bound}
		var match [512]byte
		match[0] = 42
		old := match
		if packet.PushVLAN(tc.header, true, &match) || !bytes.Equal(packet.Frame, plain) || packet.Owned || match != old {
			t.Fatal("invalid insertion changed state")
		}
	}
}
