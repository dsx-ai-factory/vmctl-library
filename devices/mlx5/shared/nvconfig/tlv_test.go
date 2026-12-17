// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package nvconfig

import (
	"encoding/binary"
	"testing"
)

func testTLV(kind, header uint32) []byte {
	p := make([]byte, 268)
	binary.BigEndian.PutUint32(p, header)
	binary.BigEndian.PutUint32(p[4:], kind)
	return p
}
func TestMFTTLVEnvelopePreservesLegalMetadataAndBounds(t *testing.T) {
	p := testTLV(LinkPort1, 0x030c0204)
	tlv, ok := DecodeTLV(p)
	if !ok || len(tlv.Value) != 4 {
		t.Fatal("official raw header rejected")
	}
	if !tlv.Reply(p, []byte{0, 0, 0, 8}) || binary.BigEndian.Uint32(p) != 0x030c0204 {
		t.Fatal("reply changed writer metadata")
	}
	for _, header := range []uint32{0, 1, 2, 3, 5, 260, 4 | 1<<31, 4 | 1<<12, 4 | 3<<22} {
		if _, ok := DecodeTLV(testTLV(LinkPort1, header)); ok {
			t.Fatalf("invalid header accepted %x", header)
		}
	}
	p = testTLV(LinkPort1, 4)
	p[8] = 1
	if _, ok := DecodeTLV(p); ok {
		t.Fatal("reserved word accepted")
	}
	if tlv.Reply(make([]byte, 12), []byte{0, 0, 0, 8}) {
		t.Fatal("short output accepted")
	}
}
func TestFixedEthernetConfigurationNeverChangesHardwareProfile(t *testing.T) {
	for _, kind := range []uint32{LinkPort1, LinkPort2} {
		p := testTLV(kind, 4)
		binary.BigEndian.PutUint32(p[12:], 8)
		if st, h := FixedEthernetRegister(true, 0x9024, true, p); !h || st != 0 {
			t.Fatal("matching Ethernet setting rejected", st)
		}
		binary.BigEndian.PutUint32(p[12:], 4)
		if st, _ := FixedEthernetRegister(true, 0x9024, true, p); st == 0 {
			t.Fatal("InfiniBand mode accepted")
		}
		binary.BigEndian.PutUint32(p[12:], 8)
		if st, _ := FixedEthernetRegister(false, 0x9024, true, p); st == 0 {
			t.Fatal("restricted host changed link configuration")
		}
		if st, _ := FixedEthernetRegister(true, 0x9024, false, p); st != 0 || binary.BigEndian.Uint32(p[12:]) != 8 {
			t.Fatal("fixed readback changed")
		}
	}
	if _, h := FixedEthernetRegister(true, 0x9024, true, testTLV(0x80, 4)); h {
		t.Fatal("unimplemented VF geometry claimed")
	}
}
