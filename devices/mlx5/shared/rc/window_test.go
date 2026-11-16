// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package rc

import "testing"

func TestWrapReorderDuplicateAndBounds(t *testing.T) {
	var w Window[int]
	w.Reset(Mask - 1)
	for _, psn := range []uint32{0, Mask, 0} {
		w.Offer(psn, int(psn))
	}
	if _, ok := w.Peek(); ok {
		t.Fatal("receive hole retired")
	}
	if w.Len() != 2 {
		t.Fatal("duplicate consumed capacity")
	}
	if w.Offer(20, 20) != Outside {
		t.Fatal("unbounded future receive")
	}
	w.Offer(Mask-1, 1)
	for _, want := range []int{1, int(Mask), 0} {
		v, ok := w.Peek()
		if !ok || v != want {
			t.Fatal("order", v, want)
		}
		w.Commit()
	}
	if w.Next != 1 || w.Len() != 0 {
		t.Fatal("wrap did not retire")
	}
	if w.Offer(Mask-1, 99) != Duplicate {
		t.Fatal("old packet replayed")
	}
	w.Offer(2, 2)
	w.Reset(10)
	if w.Len() != 0 {
		t.Fatal("reset retained future packet")
	}
}
func TestAckMustHaveBeenSent(t *testing.T) {
	for _, tc := range []struct {
		psn  uint32
		want int
	}{{Mask - 2, 0}, {Mask - 1, 1}, {Mask, 2}, {0, 3}, {1, 0}} {
		if got := Advance(Mask-1, 0, 3, tc.psn); got != tc.want {
			t.Fatalf("PSN %x: %d", tc.psn, got)
		}
	}
	if Advance(Mask-1, 2, 3, Mask-1) != 2 {
		t.Fatal("stale ACK regressed frontier")
	}
}
