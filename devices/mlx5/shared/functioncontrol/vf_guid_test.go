// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package functioncontrol

import "testing"

func TestVFGUIDPolicyWireValidation(t *testing.T) {
	p := VFGUIDPolicy{Function: 46, Fields: 3, Node: 0, Port: 123, Nonce: 1, Revision: 2}
	b := p.Encode()
	q, ok := DecodeVFGUIDPolicy(b[:])
	if !ok || q != p {
		t.Fatal(q, ok)
	}
	for _, mutate := range []func([]byte){func(b []byte) { b[11] = 1 }, func(b []byte) { b[10] = 4 }, func(b []byte) { b[9] = 64 }, func(b []byte) { clear(b[32:40]) }, func(b []byte) { clear(b[40:48]) }} {
		bad := b
		mutate(bad[:])
		if _, ok := DecodeVFGUIDPolicy(bad[:]); ok {
			t.Fatal("malformed GUID policy accepted")
		}
	}
}
