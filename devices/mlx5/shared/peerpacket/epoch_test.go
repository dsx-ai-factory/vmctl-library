// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package peerpacket

import (
	"bytes"
	"testing"
)

func TestEpochFramesKeepFunctionAndGenerationSeparateFromLegacy(t *testing.T) {
	frame := bytes.Repeat([]byte{0x51}, 64)
	b := EncodeEpochInto(nil, 46, 99, frame)
	fn, gen, p, ok := DecodeEpoch(b)
	if !ok || fn != 46 || gen != 99 || !bytes.Equal(p, frame) {
		t.Fatal(fn, gen, ok)
	}
	if _, _, ok := Decode(b); ok {
		t.Fatal("legacy admitted generation frame")
	}
	if _, _, _, ok := DecodeEpoch(Encode(1, frame)); ok {
		t.Fatal("generation decoder admitted legacy frame")
	}
	for _, change := range []func([]byte){func(b []byte) { b[12] = 1 }, func(b []byte) { b[8] = 64 }, func(b []byte) { clear(b[16:24]) }, func(b []byte) { b[10]++ }} {
		bad := append([]byte(nil), b...)
		change(bad)
		if _, _, _, ok := DecodeEpoch(bad); ok {
			t.Fatal("invalid epoch frame admitted")
		}
	}
	if EncodeEpochInto(nil, 0, 1, frame) != nil || EncodeEpochInto(nil, 1, 0, frame) != nil {
		t.Fatal("unbound generation encoded")
	}
}
