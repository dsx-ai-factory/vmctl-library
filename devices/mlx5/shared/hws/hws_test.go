// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package hws_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"

	"github.com/NVIDIA/vmctl/devices/mlx5/shared/ethernet"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/hws"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/protocol"
)

func TestTagCacheTracksDescriptorAndNotDeviceIdentity(t *testing.T) {
	var context [128]byte
	var match [512]byte
	var cache hws.TagCache
	context[38] = 0
	copy(context[96:100], []byte{255, 255, 255, 255})
	copy(match[8:12], []byte{1, 2, 3, 4})
	copy(match[:4], []byte{9, 8, 7, 6})
	tag, err := hws.SelectTag(&context, match, 4, nil, &cache)
	if err != nil || !bytes.Equal(tag[:4], []byte{1, 2, 3, 4}) {
		t.Fatalf("initial tag=%x error=%v", tag, err)
	}
	context[38] = 8
	tag, err = hws.SelectTag(&context, match, 4, nil, &cache)
	if err != nil || !bytes.Equal(tag[:4], []byte{9, 8, 7, 6}) {
		t.Fatalf("changed descriptor tag=%x error=%v", tag, err)
	}
	clear(context[:])
	context[52], context[53], context[120], context[121] = 114, 115, 255, 255
	protocol.Set(match[64:], "fte_match_set_misc", "source_port", 7)
	for _, identity := range []uint16{0x1234, 0xabcd} {
		resolver := func(port uint16) (uint16, bool) {
			if port != 7 {
				t.Fatalf("source port=%d", port)
			}
			return identity, true
		}
		tag, err = hws.SelectTag(&context, match, 4, resolver, &cache)
		if err != nil || binary.BigEndian.Uint16(tag[24:26]) != identity {
			t.Fatalf("identity %x: tag=%x error=%v", identity, tag, err)
		}
	}
	_, err = hws.SelectTag(&context, match, 4, nil, &cache)
	var rejected *hws.SelectorError
	if !errors.As(err, &rejected) || rejected.Condition != "source vport has no GVMI mapping" {
		t.Fatalf("unmapped source error=%v", err)
	}
}

func TestTagKeysDoNotAllocateAfterProgramming(t *testing.T) {
	var context [128]byte
	context[38], context[96] = 0, 255
	var cache hws.TagCache
	if _, err := hws.SelectTag(&context, [512]byte{}, 4, nil, &cache); err != nil {
		t.Fatal(err)
	}
	allocations := testing.AllocsPerRun(1000, func() {
		if _, err := hws.SelectTag(&context, [512]byte{}, 4, nil, &cache); err != nil {
			t.Fatal(err)
		}
	})
	if allocations != 0 {
		t.Fatalf("programmed tag allocations=%g", allocations)
	}
	var trivial [128]byte
	allocations = testing.AllocsPerRun(1000, func() {
		if _, err := hws.SelectTag(&trivial, [512]byte{}, 4, nil, nil); err != nil {
			t.Fatal(err)
		}
	})
	if allocations != 0 {
		t.Fatalf("trivial tag allocations=%g", allocations)
	}
}

func TestRegularAndJumboHashWireOrder(t *testing.T) {
	// Literal vectors from the unmodified DPDK mlx5dr_crc32_calc routine.
	for n, want := range []uint32{0x9f9e3bec, 0x7745c055, 0x0e2fbd44, 0xe6f446fd, 0xfcfb4766, 0x1420bcdf, 0x6d4ac1ce, 0x85913a77} {
		var tag [44]byte
		tag[20], tag[17] = 2, byte(n)
		if got := hws.TagHash(tag, 4); got != want {
			t.Fatalf("regular tag %d hash=%x want=%x", n, got, want)
		}
	}
	var tag [44]byte
	for i := range tag {
		tag[i] = byte(i + 1)
	}
	// Independent bit iteration: jumbo selectors precede the regular tag.
	var crc uint32
	for _, b := range append(append([]byte{}, tag[32:]...), tag[:32]...) {
		crc ^= uint32(b)
		for range 8 {
			if crc&1 != 0 {
				crc = crc>>1 ^ 0xedb88320
			} else {
				crc >>= 1
			}
		}
	}
	want := uint32(byte(crc))<<24 | uint32(byte(crc>>8))<<16 | uint32(byte(crc>>16))<<8 | uint32(byte(crc>>24))
	if got := hws.TagHashBytes(&tag, 5); got != want {
		t.Fatalf("jumbo hash=%x want=%x", got, want)
	}
}

func TestPacketEditsPreserveBorrowedBytesAndIngressMetadata(t *testing.T) {
	frame := make([]byte, 42)
	copy(frame[:6], []byte{2, 0, 0, 0, 0, 1})
	binary.BigEndian.PutUint16(frame[12:], 0x806)
	original := bytes.Clone(frame)
	var match [512]byte
	binary.BigEndian.PutUint32(match[236:], 0x12345678)
	p := hws.Packet{Frame: frame, MaxFrame: 9238}
	if !p.SetEtherType(hws.EtherTypeEdit{Value: 0x800, Reparse: true}, &match) {
		t.Fatal("EtherType edit failed")
	}
	if !bytes.Equal(original, frame) || !p.Owned || binary.BigEndian.Uint16(p.Frame[12:]) != 0x800 {
		t.Fatal("borrowed packet modified or edit missing")
	}
	if binary.BigEndian.Uint32(match[236:]) != 0x12345678 {
		t.Fatal("reparse changed ingress metadata")
	}
	metadataOnly := hws.PatternEdit{Operations: [][8]byte{{0x10, 0x51, 0, 0}}, Arguments: []byte{0, 0, 0, 0, 0xab, 0xcd, 0xef, 0x12}}
	if !p.ApplyPattern(&metadataOnly, &match) || binary.BigEndian.Uint32(match[236:]) != 0xabcdef12 {
		t.Fatal("pattern metadata SET failed")
	}
	before, previous := bytes.Clone(p.Frame), match
	metadataOnly.Arguments = metadataOnly.Arguments[:7]
	if p.ApplyPattern(&metadataOnly, &match) || !bytes.Equal(p.Frame, before) || match != previous {
		t.Fatal("truncated ARG partially published an edit")
	}
}

func TestSTCDecodingDoesNotResolveOrOwnTargets(t *testing.T) {
	var context [128]byte
	binary.BigEndian.PutUint64(context[:8], 1)
	context[18], context[19] = 3, 0x82
	binary.BigEndian.PutUint32(context[32:], 0x123456)
	d, err := hws.DecodeSTC(0xc, context[:])
	if err != nil || d.Target != 0x123456 || d.Context[17] != 0xc || binary.BigEndian.Uint64(d.Context[:8]) != 0 {
		t.Fatalf("decoded descriptor=%+v error=%v", d, err)
	}
	if context[17] != 0 || binary.BigEndian.Uint64(context[:8]) != 1 {
		t.Fatal("decoder modified caller bytes")
	}
	// Existence, owner, table type and retirement are the model's responsibility.
	context[32] = 1
	_, err = hws.DecodeSTC(0xc, context[:])
	var rejected *hws.DescriptorError
	if !errors.As(err, &rejected) || rejected.Status != 3 {
		t.Fatalf("reserved table ID error=%v", err)
	}
	context[32] = 0
	context[18], context[19] = 6, 0x12
	context[36] = 0x52
	_, err = hws.DecodeSTC(0, context[:])
	if !errors.As(err, &rejected) || rejected.Status != 2 {
		t.Fatalf("unsupported policer domain error=%v", err)
	}
	if _, err = hws.DecodeSTC(0xc, context[:127]); !errors.As(err, &rejected) || rejected.Status != 3 {
		t.Fatalf("truncated STC error=%v", err)
	}
}

func TestSTCMetadataFormsAndReservedBytes(t *testing.T) {
	for _, word := range []uint64{0x3081000000560000, 0x3081000800520400, 0x3052000000500000} {
		var context [128]byte
		binary.BigEndian.PutUint64(context[:8], 1)
		context[18], context[19] = 6, 5
		binary.BigEndian.PutUint64(context[32:], word)
		if _, err := hws.DecodeSTC(0, context[:]); err != nil {
			t.Fatalf("metadata %x: %v", word, err)
		}
		context[47] = 1
		if _, err := hws.DecodeSTC(0, context[:]); err == nil {
			t.Fatalf("metadata %x accepted reserved operand", word)
		}
	}
	for n := 0; n < 128; n++ {
		if hws.ValidLeaf(hws.STE, make([]byte, n)) {
			t.Fatalf("accepted %d-byte STE context", n)
		}
	}
}

func TestEncapsulationHonorsCallerFrameBound(t *testing.T) {
	frame := make([]byte, 42)
	binary.BigEndian.PutUint16(frame[12:], 0x806)
	binary.BigEndian.PutUint16(frame[14:], 1)
	binary.BigEndian.PutUint16(frame[16:], 0x800)
	frame[18], frame[19] = 6, 4
	binary.BigEndian.PutUint16(frame[20:], 1)
	header := make([]byte, hws.HeaderInsertSize)
	binary.BigEndian.PutUint16(header[12:], 0x800)
	header[14], header[23], header[42] = 0x45, 17, 8
	p := hws.Packet{Frame: frame, MaxFrame: 91}
	if p.InsertHeader(&hws.HeaderInsert{Arguments: header}) || p.Owned {
		t.Fatal("exceeded caller's frame bound")
	}
	p.MaxFrame = 92
	calls := 0
	p.AcquirePacket = func(n int) []byte { calls++; return make([]byte, n) }
	if !p.InsertHeader(&hws.HeaderInsert{Arguments: header}) || calls != 1 || len(p.Frame) != 92 {
		t.Fatal("valid bounded encapsulation failed")
	}
	if ethernet.Checksum(p.Frame[14:34], 0) != 0 {
		t.Fatal("outer IPv4 checksum is invalid")
	}
}
