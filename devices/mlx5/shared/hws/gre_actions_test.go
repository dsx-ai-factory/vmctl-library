// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package hws

import (
	"bytes"
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/ethernet"
	"testing"
)

func TestGREKeyedPacketActions(t *testing.T) {
	outer := greMissFrame(false)
	inner := bytes.Clone(outer[42:])
	t.Run("descriptor", func(t *testing.T) {
		var ctx [128]byte
		ctx[7], ctx[18], ctx[19], ctx[32], ctx[35] = 1, 6, 0xb, 0x48, 21
		if _, err := DecodeSTC(0xc, ctx[:]); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("encap", func(t *testing.T) {
		p := Packet{Frame: bytes.Clone(inner), MaxFrame: 200}
		args := bytes.Clone(outer[:42])
		before := bytes.Clone(args)
		if !p.InsertHeader(&HeaderInsert{Arguments: args, Size: 42}) {
			t.Fatal("42-byte keyed GRE insertion rejected")
		}
		if !bytes.Equal(p.Frame, outer) || !bytes.Equal(args, before) {
			t.Fatal("GRE frame differs or template mutated")
		}
	})
	t.Run("decap", func(t *testing.T) {
		input := bytes.Clone(outer)
		p := Packet{Frame: input, MaxFrame: 200}
		var match [512]byte
		match[212] = 123
		if !p.DecapVXLAN(true, &match) || !bytes.Equal(p.Frame, inner) || !bytes.Equal(input, outer) || match[212] != 123 {
			t.Fatal("keyed GRE decap failed or mutated metadata/input")
		}
	})
	t.Run("inner-ip-and-key", func(t *testing.T) {
		payload := benchmarkUDPFrame(false)
		frame := append(bytes.Clone(outer[:42]), payload...)
		binary.BigEndian.PutUint16(frame[16:], uint16(len(frame)-14))
		match := ethernet.PacketMatch(frame)
		expected := ethernet.PacketMatchOuter(payload)
		if !bytes.Equal(match[128:192], expected[:64]) {
			t.Fatal("inner tuple missing")
		}
		var ctx [128]byte
		ctx[39] = 99
		for i := 100; i < 104; i++ {
			ctx[i] = 0xff
		}
		gvmi := func(uint16) (uint16, bool) { return 0, true }
		var cache TagCache
		tag, err := selectTagFormat(&ctx, match, 4, gvmi, &cache)
		legacy, oldErr := selectTagFormatLegacy(&ctx, match, 4, gvmi)
		if err != nil || oldErr != nil || legacy != tag || binary.BigEndian.Uint32(tag[4:8]) != 42 {
			t.Fatalf("GRE key extraction tag=%x legacy=%x errors=%v,%v", tag, legacy, err, oldErr)
		}
		binary.BigEndian.PutUint32(frame[38:], 43)
		next, err := selectTagFormat(&ctx, ethernet.PacketMatch(frame), 4, gvmi, &cache)
		if err != nil || tag == next || binary.BigEndian.Uint32(next[4:8]) != 43 {
			t.Fatal("GRE key mismatch did not change tag")
		}
	})
}

func TestGREPacketActionsRejectMalformed(t *testing.T) {
	outer := greMissFrame(false)
	for _, at := range []int{14, 16, 20, 23, 34, 35, 36} {
		bad := bytes.Clone(outer)
		bad[at] ^= 0xff
		before := bytes.Clone(bad)
		p := Packet{Frame: bad, MaxFrame: 200}
		var match [512]byte
		if p.DecapVXLAN(true, &match) || p.Owned || !bytes.Equal(p.Frame, before) {
			t.Fatalf("malformed byte%d decapped or mutated", at)
		}
	}
	for _, at := range []int{14, 20, 23, 34, 35, 36} {
		args := bytes.Clone(outer[:42])
		args[at] ^= 0xff
		inner := bytes.Clone(outer[42:])
		p := Packet{Frame: inner, MaxFrame: 200}
		if p.InsertHeader(&HeaderInsert{Arguments: args, Size: 42}) || p.Owned || !bytes.Equal(p.Frame, inner) {
			t.Fatalf("malformed template byte%d accepted", at)
		}
	}
}
