// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package steering

import (
	"encoding/binary"
	"encoding/hex"
	"testing"
)

func TestMetadataSetCopyAndValidation(t *testing.T) {
	decode := func(s string) []byte {
		b, err := hex.DecodeString(s)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	var match [512]byte
	binary.BigEndian.PutUint32(match[236:], 0xabcd5678)
	action, ok := ParseMetadataAction(decode("1051101000000034"))
	if !ok {
		t.Fatal("SET parse")
	}
	action.Apply(&match)
	if binary.BigEndian.Uint32(match[236:]) != 0x00345678 {
		t.Fatal("SET mask")
	}
	action, ok = ParseMetadataAction(decode("3051080800520000"))
	if !ok {
		t.Fatal("COPY parse")
	}
	action.Apply(&match)
	if binary.BigEndian.Uint32(match[232:]) != 0x56 {
		t.Fatal("COPY bit slice")
	}
	for _, s := range []string{"", "105110", "1051e01000000034", "10511f0200000034", "1059000000000034", "2051000000000034", "3051000200521f00", "3051000100520001"} {
		if _, ok := ParseMetadataAction(decode(s)); ok {
			t.Fatal("malformed action accepted", s)
		}
	}
	for field := uint16(0x51); field <= 0x58; field++ {
		at, ok := MetadataRegister(field)
		if !ok || at != 236-4*int(field-0x51) {
			t.Fatal("register layout")
		}
	}
}
