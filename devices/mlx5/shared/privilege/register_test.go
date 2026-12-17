// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package privilege

import (
	"encoding/binary"
	"testing"
)

func privilegeTLV(mode Mode, access uint32) []byte {
	p := make([]byte, 16)
	binary.BigEndian.PutUint32(p, 4|access<<22)
	binary.BigEndian.PutUint32(p[4:], NVHostPrivilege)
	copy(p[12:], EncodeTLV(mode))
	return p
}
func TestStaticPrivilegeUsesConfiguredAuthorityAndNeverEscalates(t *testing.T) {
	p := privilegeTLV(ZeroTrust, 0)
	binary.BigEndian.PutUint32(p[12:], Limited|7)
	if st, h := StaticRegister(DPU, ZeroTrust, 0x9024, true, p); !h || st != 0 {
		t.Fatalf("matching restriction failed %d", st)
	}
	for _, role := range []Role{Host, 0, 99} {
		if st, _ := StaticRegister(role, ZeroTrust, 0x9024, true, privilegeTLV(ZeroTrust, 0)); st == 0 {
			t.Fatal("untrusted setter accepted", role)
		}
	}
	if st, _ := StaticRegister(DPU, ZeroTrust, 0x9024, true, privilegeTLV(TrustedHost, 0)); st == 0 {
		t.Fatal("configured policy elevated")
	}
	if st, _ := StaticRegister(DPU, ZeroTrust, 0x9024, true, privilegeTLV(ZeroTrust, 2)); st == 0 {
		t.Fatal("factory mode mutation")
	}
	for _, access := range []uint32{0, 1, 2} {
		p := privilegeTLV(TrustedHost, access)
		if st, _ := StaticRegister(Host, ZeroTrust, 0x9024, false, p); st != 0 || binary.BigEndian.Uint32(p[12:]) != Limited {
			t.Fatal("query does not reflect configured policy", access, st)
		}
	}
	p = privilegeTLV(ZeroTrust, 0)
	binary.BigEndian.PutUint32(p[4:], NVHostPrivilege|1<<18)
	if _, h := StaticRegister(DPU, ZeroTrust, 0x9024, true, p); h {
		t.Fatal("unmodeled second host TLV claimed")
	}
	p = privilegeTLV(ZeroTrust, 0)
	p[0] |= 0x02 // over_en metadata bit25
	if st, _ := StaticRegister(DPU, ZeroTrust, 0x9024, true, p); st != 0 {
		t.Fatal("legal writer metadata denied", st)
	}
	p = privilegeTLV(ZeroTrust, 0)
	// Actual mstprivhost raw header 0x03000204, with mlxconfig's writer ID 0xc.
	binary.BigEndian.PutUint32(p, 0x030c0204)
	binary.BigEndian.PutUint32(p[12:], Limited|7)
	if st, _ := StaticRegister(DPU, ZeroTrust, 0x9024, true, p); st != 0 {
		t.Fatal("official raw SET header denied", st)
	}
	p = privilegeTLV(ZeroTrust, 0)
	p[8] = 1
	if st, _ := StaticRegister(DPU, ZeroTrust, 0x9024, true, p); st == 0 {
		t.Fatal("reserved metadata accepted")
	}
}
func TestStaticPrivilegeManagementInventory(t *testing.T) {
	for _, role := range []Role{Host, DPU} {
		p := make([]byte, 16)
		st, h := StaticRegister(role, ZeroTrust, 0x9034, false, p)
		want := uint32(3)
		if role == DPU {
			want |= 4
		}
		if !h || st != 0 || binary.BigEndian.Uint32(p) != want {
			t.Fatal("wrong management capabilities", role, st, p)
		}
		p = make([]byte, 128)
		st, _ = StaticRegister(role, ZeroTrust, 0x904a, false, p)
		host := uint32(0)
		if role == DPU {
			host = 1
		}
		if st != 0 || binary.BigEndian.Uint32(p[4:]) != host || binary.BigEndian.Uint32(p[8:]) != 3 {
			t.Fatal("wrong host inventory")
		}
	}
	p := make([]byte, 128)
	StaticRegister(Host, TrustedHost, 0x904a, false, p)
	if binary.BigEndian.Uint32(p[8:]) != 1 {
		t.Fatal("standalone host invented embedded management")
	}
}

func TestStaticNVQCProbesDoNotAdvertiseUnknownTLVs(t *testing.T) {
	for _, kind := range []uint32{0, NVHostPrivilege, NVHostPrivilege | 1<<18, 0xffffffff} {
		p := make([]byte, 8)
		binary.BigEndian.PutUint32(p, kind)
		st, handled := StaticRegister(DPU, ZeroTrust, 0x9030, false, p)
		want := uint32(0)
		if kind == NVHostPrivilege {
			want = 3
		}
		if !handled || st != 0 || binary.BigEndian.Uint32(p[4:]) != want {
			t.Fatalf("probe %x: %d %x", kind, st, p)
		}
	}
}
