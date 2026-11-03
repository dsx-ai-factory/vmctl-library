// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: Apache-2.0
package functioncontrol

import "testing"

func TestChallengeRevokesAndRejectsStaleGrant(t *testing.T) {
	var h Host
	h.Begin(10)
	if !h.Apply(Message{State, 10, true, 2}) || !h.Enabled() {
		t.Fatal("grant")
	}
	h.Begin(11)
	if h.Enabled() || h.Apply(Message{State, 10, true, 2}) {
		t.Fatal("stale grant crossed reset")
	}
	if h.Apply(Message{Request, 11, true, 0}) {
		t.Fatal("wrong direction")
	}
	if !h.Apply(Message{State, 11, true, 2}) {
		t.Fatal("current grant")
	}
	h.Revoke()
	if h.Enabled() {
		t.Fatal("disconnect retained grant")
	}
}
func TestWireValidation(t *testing.T) {
	for _, m := range []Message{{Kind: Hello}, {Kind: Request, Nonce: 9}, {State, 9, true, 2}, {State, 9, false, 2}} {
		b := m.Encode()
		got, ok := Decode(b[:])
		if !ok || got != m {
			t.Fatalf("round trip %+v", m)
		}
		for _, i := range []int{0, 8, 9, 24, 25} {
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
	for _, m := range []Message{{Kind: State}, {Hello, 1, false, 0}, {Request, 1, true, 0}} {
		b := m.Encode()
		if _, ok := Decode(b[:]); ok {
			t.Fatalf("invalid %+v", m)
		}
	}
}
