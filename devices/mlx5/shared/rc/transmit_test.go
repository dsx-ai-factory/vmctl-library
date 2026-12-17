// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package rc

import "testing"

func TestTransmitLossAndACKCredits(t *testing.T) {
	var w TransmitWindow
	if w.Limit() != WindowSize {
		t.Fatal("initial window")
	}
	w.Loss()
	if w.Limit() != 8 {
		t.Fatal("loss")
	}
	w.Progress(7)
	if w.Limit() != 8 {
		t.Fatal("grew before a window of progress")
	}
	w.Progress(1)
	if w.Limit() != 9 {
		t.Fatal("ACK growth")
	}
	for i := 0; i < 8; i++ {
		w.Loss()
	}
	if w.Limit() != 1 {
		t.Fatal("minimum")
	}
	w.Progress(0)
	w.Progress(-1)
	if w.Limit() != 1 {
		t.Fatal("non-progress")
	}
	for i := 0; i < 1000; i++ {
		w.Progress(1)
	}
	if w.Limit() != WindowSize {
		t.Fatal("ceiling")
	}
}
