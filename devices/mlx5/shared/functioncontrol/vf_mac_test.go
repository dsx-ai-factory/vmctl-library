// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package functioncontrol

import "testing"

func TestVFMACPolicyFencesSlotSessionAndRevision(t *testing.T) {
	p := VFMACPolicy{Function: 46, MAC: [6]byte{2, 1, 2, 3, 4, 5}, Nonce: 7, Revision: 9}
	b := p.Encode()
	if got, ok := DecodeVFMACPolicy(b[:]); !ok || got != p {
		t.Fatal(got, ok)
	}
	for _, change := range []func([]byte){func(b []byte) { b[9] = 0 }, func(b []byte) { b[9] = 64 }, func(b []byte) { b[10] = 1 }, func(b []byte) { clear(b[10:16]) }, func(b []byte) { clear(b[16:24]) }, func(b []byte) { clear(b[24:]) }} {
		bad := b
		change(bad[:])
		if _, ok := DecodeVFMACPolicy(bad[:]); ok {
			t.Fatal("invalid VF MAC policy accepted")
		}
	}
}
