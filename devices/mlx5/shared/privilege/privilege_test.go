// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package privilege

import (
	"encoding/binary"
	"testing"
)

func TestPrivilegeIsFailClosedAndHostCannotEscalate(t *testing.T) {
	for _, mode := range []Mode{0, TrustedHost, ZeroTrust, 99} {
		for _, role := range []Role{0, Host, DPU, 99} {
			want := mode.Valid() && (role == DPU || role == Host && mode == TrustedHost)
			if CanManage(role, mode) != want {
				t.Fatalf("role=%v mode=%v", role, mode)
			}
		}
	}
	for _, factory := range []bool{false, true} {
		if _, status := DecodeTLV(Host, true, factory, EncodeTLV(TrustedHost)); status != 6 {
			t.Fatal("host elevated itself")
		}
	}
	if _, status := DecodeTLV(DPU, true, true, EncodeTLV(TrustedHost)); status != 6 {
		t.Fatal("factory write accepted")
	}
	word := EncodeTLV(ZeroTrust)
	binary.BigEndian.PutUint32(word, Limited|RestrictionMask)
	if mode, status := DecodeTLV(DPU, true, false, word); mode != ZeroTrust || status != 0 {
		t.Fatalf("restriction word: %v %d", mode, status)
	}
	binary.BigEndian.PutUint32(word, Limited|0x10)
	if _, status := DecodeTLV(DPU, true, false, word); status != 7 {
		t.Fatal("unknown restriction accepted")
	}
	if binary.BigEndian.Uint32(EncodeTLV(0)) != Limited {
		t.Fatal("unknown authority reported privileged")
	}
}
