// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package functioncontrol

import "testing"

func TestChallengeRevokesAndRejectsStaleGrant(t *testing.T) {
	var h Host
	h.Begin(10)
	if !h.Apply(Message{Kind: State, Nonce: 10, Enabled: true, Admin: 2, TxWindow: true}) || !h.Enabled() {
		t.Fatal("grant")
	}
	h.Begin(11)
	if h.Enabled() || h.Apply(Message{Kind: State, Nonce: 10, Enabled: true, Admin: 2, TxWindow: true}) {
		t.Fatal("stale grant crossed reset")
	}
	if h.Apply(Message{Kind: Request, Nonce: 11, Enabled: true, Admin: 0}) {
		t.Fatal("wrong direction")
	}
	if !h.Apply(Message{Kind: State, Nonce: 11, Enabled: true, Admin: 2, TxWindow: true}) {
		t.Fatal("current grant")
	}
	h.Revoke()
	if h.Enabled() {
		t.Fatal("disconnect retained grant")
	}
}
func TestWireValidation(t *testing.T) {
	for _, m := range []Message{{Kind: Hello}, {Kind: Request, Nonce: 9}, {Kind: State, Nonce: 9, Enabled: true, Admin: 2, TxWindow: true}, {Kind: State, Nonce: 9, Enabled: false, Admin: 2}} {
		b := m.Encode()
		got, ok := Decode(b[:])
		if !ok || got != m {
			t.Fatalf("round trip %+v", m)
		}
		for _, i := range []int{0, 8, 9, 24, 25, 26, 27} {
			bad := b
			bad[i] = 255
			if _, ok := Decode(bad[:]); ok {
				t.Fatalf("accepted byte %d", i)
			}
		}
		if _, ok := Decode(b[:24]); ok {
			t.Fatal("short")
		}
	}
	for _, m := range []Message{{Kind: State}, {Kind: Hello, Nonce: 1, Enabled: false, Admin: 0}, {Kind: Request, Nonce: 1, Enabled: true, Admin: 0}} {
		b := m.Encode()
		if _, ok := Decode(b[:]); ok {
			t.Fatalf("invalid %+v", m)
		}
	}
}
