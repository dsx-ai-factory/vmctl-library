// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package nvconfig

import (
	"encoding/binary"
	"testing"
)

func TestNoOptionROMInventoryCannotEnableROM(t *testing.T) {
	for _, kind := range []uint32{0x101, 0x03000221, 0x03000195, 0x03000202, 0x03000222, 0x03000196, 0x03000206, 0x03000621} {
		p := testTLV(kind, 256)
		if st, h := NoOptionROMRegister(true, 0x9024, false, p); !h || st != 0 {
			t.Fatalf("absent ROM inventory %x: %d", kind, st)
		}
		length := int(binary.BigEndian.Uint32(p) & 0x1ff)
		for _, v := range p[12 : 12+length] {
			if v != 0 {
				t.Fatal("absent ROM has enabled settings")
			}
		}
		p[12] = 1
		if st, _ := NoOptionROMRegister(true, 0x9024, true, p); st == 0 {
			t.Fatal("ROM-enabling write acknowledged")
		}
	}
	for _, kind := range []uint32{0x03000223, 0x03000a21, 0x03040221} {
		if _, h := NoOptionROMRegister(true, 0x9024, false, testTLV(kind, 256)); h {
			t.Fatalf("unmodeled selector claimed %x", kind)
		}
	}
}
func TestCapabilityQueriesPreserveHostSelectorWithoutAuthority(t *testing.T) {
	p := make([]byte, 8)
	binary.BigEndian.PutUint32(p, LinkPort1)
	binary.BigEndian.PutUint32(p[4:], 1<<9)
	if st, _ := FixedEthernetRegister(false, 0x9030, false, p); st != 0 || binary.BigEndian.Uint32(p[4:]) != (1<<9|3) {
		t.Fatal("valid selector metadata rejected", st, p)
	}
	binary.BigEndian.PutUint32(p[4:], 1<<8)
	if CapabilityReply(p, 3) {
		t.Fatal("reserved capability input accepted")
	}
}
