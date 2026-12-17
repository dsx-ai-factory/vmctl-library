// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package firmware

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestReadOnlyInventoryReportsSuppliedSelection(t *testing.T) {
	id := Identity{ChipID: 0x224, Ports: 2, MAC: [6]byte{2, 0x49, 1, 0, 1, 1}, Major: 82, Minor: 48, Sub: 1886, PSID: "MT_0000001774", Description: "vmctl software NIC", VersionString: "VMCTL_SOFTWARE"}
	mgir := make([]byte, 160)
	if st, ok := InventoryRegister(id, 0x9020, false, mgir); st != 0 || !ok {
		t.Fatal(st, ok)
	}
	if binary.BigEndian.Uint32(mgir) != 0x224 || !bytes.Equal(mgir[18:24], id.MAC[:]) || string(mgir[48:61]) != id.PSID || binary.BigEndian.Uint32(mgir[68:]) != 82 || binary.BigEndian.Uint32(mgir[72:]) != 48 || binary.BigEndian.Uint32(mgir[76:]) != 1886 {
		t.Fatalf("wrong MGIR: %x", mgir)
	}
	query := make([]byte, 148)
	query[11] = 1
	binary.BigEndian.PutUint16(query[22:], 124)
	if st, _ := InventoryRegister(id, 0x9061, false, query); st != 0 {
		t.Fatal(st)
	}
	if query[24]&0x20 != 0 || binary.BigEndian.Uint32(query[28:]) != 0x5230075e {
		t.Fatalf("invented date or wrong numeric version: %x", query)
	}
	caps := make([]byte, 148)
	binary.BigEndian.PutUint16(caps[22:], 124)
	if st, _ := InventoryRegister(id, 0x9061, false, caps); st != 0 || binary.BigEndian.Uint32(caps[24:]) != 3 {
		t.Fatal("wrong read-only capabilities")
	}
	for _, v := range caps[28:] {
		if v != 0 {
			t.Fatal("write capacity or read enable advertised")
		}
	}
	idle := make([]byte, 32)
	if st, _ := InventoryRegister(id, 0x9062, false, idle); st != 0 || !bytes.Equal(idle, make([]byte, 32)) {
		t.Fatal("invented update handle")
	}
	for _, reg := range []uint16{0x9020, 0x907f, 0x9060, 0x9061, 0x9062, 0x9063, 0x9064} {
		if st, ok := InventoryRegister(id, reg, true, make([]byte, 160)); !ok || st == 0 {
			t.Fatalf("write to %x accepted", reg)
		}
	}
	if st, ok := InventoryRegister(id, 0xffff, true, nil); ok || st != 0 {
		t.Fatal("unknown register consumed")
	}
}

func TestNoProvisionedTimestampIsExplicitAndReadOnly(t *testing.T) {
	for _, flag := range []byte{0, 0x40} {
		data := make([]byte, 20)
		data[0] = flag
		if status, handled := InventoryRegister(Identity{}, 0x902c, false, data); !handled || status != 0 || data[0] != flag || !allZero(data[1:]) {
			t.Fatalf("empty timestamp: %x", data)
		}
		if status, _ := InventoryRegister(Identity{}, 0x902c, true, data); status == 0 {
			t.Fatal("timestamp mutation accepted")
		}
	}
	data := make([]byte, 20)
	data[0] = 0x80
	if status, _ := InventoryRegister(Identity{}, 0x902c, false, data); status == 0 {
		t.Fatal("clear flag accepted on GET")
	}
}

func TestMGIRAcceptsFWCTLPaddedReadWithoutUnknownTail(t *testing.T) {
	p := make([]byte, 1024)
	if st, _ := InventoryRegister(Identity{ChipID: 0x224, Ports: 2, PSID: "MT_0000001774"}, 0x9020, false, p); st != 0 || binary.BigEndian.Uint32(p[8:]) != 0x224 {
		t.Fatal("fwctl initial hardware identity", st)
	}
	for _, v := range p[160:] {
		if v != 0 {
			t.Fatal("unmodeled MGIR tail returned")
		}
	}
	p = make([]byte, 1024)
	p[160] = 1
	if st, _ := InventoryRegister(Identity{}, 0x9020, false, p); st == 0 {
		t.Fatal("unknown MGIR selector in padded region accepted")
	}
}

func TestFirmwareEncryptionProfileIsExplicit(t *testing.T) {
	for _, encrypted := range []bool{false, true} {
		id := Identity{EncryptedFirmware: encrypted}
		p := make([]byte, 160)
		if st, ok := InventoryRegister(id, 0x9020, false, p); st != 0 || !ok {
			t.Fatal(st, ok)
		}
		if (p[87]&8 != 0) != encrypted {
			t.Fatalf("MGIR encryption does not match profile %v", encrypted)
		}
		if p[32] != 0 || p[87]&^byte(8) != 0 {
			t.Fatal("encryption invented security attributes")
		}
		for _, group := range []byte{0, 1} {
			p = make([]byte, 72)
			p[1] = group
			if st, ok := InventoryRegister(id, 0x907f, false, p); st != 0 || !ok {
				t.Fatal(st, ok)
			}
			got := binary.BigEndian.Uint32(p[48:52])
			want := uint32(0)
			if encrypted && group == 0 {
				want = 1 << 8
			}
			if got != want {
				t.Fatalf("MCAM profile=%v group=%d: %#x, want %#x", encrypted, group, got, want)
			}
		}
	}
}
