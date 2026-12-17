// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package functioncontrol

import "testing"

func TestVFStateAndPolicyValidateBoundedFunctionIdentity(t *testing.T) {
	s := VFState{Function: 46, Total: 46, Count: 46, Generation: 9, Present: true, Vport: VportSnapshot{Nonce: 3, Admin: 2}}
	b := s.Encode()
	got, ok := DecodeVFState(b[:])
	if !ok || got != s {
		t.Fatal(got, ok)
	}
	for _, change := range []func([]byte){func(b []byte) { b[9] = 0 }, func(b []byte) { b[11] = 64 }, func(b []byte) { b[13] = 45 }, func(b []byte) { b[14] = 2 }, func(b []byte) { b[24] = 1 }, func(b []byte) { clear(b[16:24]) }} {
		bad := append([]byte(nil), b[:]...)
		change(bad)
		if _, ok := DecodeVFState(bad); ok {
			t.Fatal("invalid state admitted")
		}
	}
	p := VFPolicy{Function: 46, Admin: 0, Nonce: 3, Generation: 9}
	wire := p.Encode()
	if got, ok := DecodeVFPolicy(wire[:]); !ok || got != p {
		t.Fatal(got, ok)
	}
	wire[11] = 1
	if _, ok := DecodeVFPolicy(wire[:]); ok {
		t.Fatal("reserved policy field admitted")
	}
}
