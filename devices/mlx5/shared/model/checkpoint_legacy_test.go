// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: MIT
package model

import (
	"os"
	"testing"
)

// This fixture was emitted by the previous version-3 codec, before DPA graph
// nodes and shared pacer identities existed.
func TestCheckpointLegacyV3Pacer(t *testing.T) {
	target, _ := newTestModel(t)
	name := "testdata/checkpoint-v3-pacer.json"
	if target.connectX9 {
		name = "testdata/checkpoint-v3-pacer-cx9.json"
	}
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if err := target.Deserialize(data); err != nil {
		t.Fatal(err)
	}
	q := target.rdmaQPs[23]
	if q == nil || q.state != 3 || q.pacer == nil {
		t.Fatal("legacy queue/pacer lost")
	}
	if interval, err := q.pacer.Interval(1500); err != nil || interval != 40 {
		t.Fatal("legacy pacer changed", interval, err)
	}
}
