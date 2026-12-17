// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package peerpacket

import (
	"bytes"
	"testing"
)

func TestExistingBF3WireFormat(t *testing.T) {
	// Fixed wire fixture protects interoperability with pre-extraction BF3.
	header := []byte{'M', 'L', 'X', '5', 'P', 'K', 'T', 1, 63, 0, 14, 0, 0, 0, 0, 0}
	frame := []byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13}
	want := append(header, frame...)
	if got := Encode(63, frame); !bytes.Equal(got, want) {
		t.Fatalf("changed wire: %x", got)
	}
	fn, got, ok := Decode(want)
	if !ok || fn != 63 || !bytes.Equal(got, frame) {
		t.Fatal("existing frame rejected")
	}
	for _, offset := range []int{7, 9, 11, 12, 15} {
		bad := bytes.Clone(want)
		bad[offset] ^= 0x80
		if _, _, ok := Decode(bad); ok {
			t.Fatalf("accepted malformed header at %d", offset)
		}
	}
	if _, _, ok := Decode(append(want, 0)); ok {
		t.Fatal("accepted trailing data")
	}
	if _, _, ok := Decode(want[:len(want)-1]); ok {
		t.Fatal("accepted truncated frame")
	}
	if Encode(64, frame) != nil || Encode(0, frame[:13]) != nil || Encode(0, make([]byte, MaxFrame+1)) != nil {
		t.Fatal("accepted out-of-range frame")
	}
}

func TestTunnelHeadroomRoundTrip(t *testing.T) {
	for _, size := range []int{9216 + 22, 9266 + 22, MaxFrame} {
		frame := bytes.Repeat([]byte{0xab}, size)
		wire := Encode(1, frame)
		fn, got, ok := Decode(wire)
		if !ok || fn != 1 || !bytes.Equal(got, frame) {
			t.Fatalf("frame size %d did not round trip", size)
		}
	}
}
