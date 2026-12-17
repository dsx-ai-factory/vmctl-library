// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package model

import "testing"

func TestHealthCountsChangesOnly(t *testing.T) {
	h := NewHealth()
	if state, generation := h.Snapshot(); state != HealthOK || generation != 0 {
		t.Fatalf("new GPU health = %d, generation %d; want ok, 0", state, generation)
	}
	if h.Set(false) {
		t.Fatal("clearing a healthy GPU was a change")
	}
	for step, tt := range []struct {
		failed         bool
		changed        bool
		wantState      uint32
		wantGeneration uint32
	}{
		{true, true, HealthFailed, 1},
		{true, false, HealthFailed, 1},
		{false, true, HealthOK, 2},
		{false, false, HealthOK, 2},
		{true, true, HealthFailed, 3},
	} {
		if got := h.Set(tt.failed); got != tt.changed {
			t.Fatalf("step %d: Set(%v) = %v, want %v", step, tt.failed, got, tt.changed)
		}
		if state, generation := h.Snapshot(); state != tt.wantState || generation != tt.wantGeneration {
			t.Fatalf("step %d: health %d, generation %d; want %d, %d", step, state, generation, tt.wantState, tt.wantGeneration)
		}
	}
}

func TestFaultMarkerNamesTheGPU(t *testing.T) {
	for index, want := range []string{"fault-gpu0", "fault-gpu1", "fault-gpu2", "fault-gpu3"} {
		if got := FaultMarker(uint32(index)); got != want {
			t.Fatalf("FaultMarker(%d) = %q, want %q", index, got, want)
		}
	}
}
