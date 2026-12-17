// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package ethernet

import (
	"bytes"
	"encoding/hex"
	"testing"
)

func TestVLANEdits(t *testing.T) {
	decode := func(s string) []byte {
		b, err := hex.DecodeString(s)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	plain := decode("00112233445566778899aabb080001020304")
	tagged := decode("00112233445566778899aabb8100b123080001020304")
	stacked := decode("00112233445566778899aabb88a800078100b123080001020304")
	for _, test := range []struct {
		name     string
		in, want []byte
		pop      bool
		push     uint32
	}{
		{"push", plain, tagged, false, 0x8100b123},
		{"pop", tagged, plain, true, 0},
		{"untagged pop", plain, plain, true, 0},
		{"stack", tagged, stacked, false, 0x88a80007},
		{"unstack", stacked, tagged, true, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			original := bytes.Clone(test.in)
			got, ok := EditVLAN(test.in, test.pop, test.push, 9216)
			if !ok || !bytes.Equal(got, test.want) || !bytes.Equal(test.in, original) {
				t.Fatalf("got %x ok %v", got, ok)
			}
		})
	}
	replacement, ok := EditVLAN(tagged, true, 0x88a80007, len(tagged))
	if !ok || !bytes.Equal(replacement, decode("00112233445566778899aabb88a80007080001020304")) {
		t.Fatal("replacement order")
	}
	for _, test := range []struct {
		frame []byte
		push  uint32
		limit int
	}{
		{plain[:13], 0, 9216}, {tagged[:17], 0, 9216}, {stacked[:21], 0, 9216},
		{plain, 0x81000001, len(plain)}, {plain, 0x08000001, 9216}, {plain, 0x81000fff, 9216},
	} {
		if _, ok := EditVLAN(test.frame, false, test.push, test.limit); ok {
			t.Fatal("invalid edit accepted")
		}
	}
}
