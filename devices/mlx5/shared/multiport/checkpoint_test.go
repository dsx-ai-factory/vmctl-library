// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: MIT
package multiport

import "testing"

func TestCheckpointRejectsRootAuthority(t *testing.T) {
	for _, w := range []*Wire{{rootPending: &RootOperation{}}, {rootReceivedTable: 7}} {
		if err := w.CheckpointReady(); err == nil || err.Error() != "checkpoint does not support active multiport root bindings" {
			t.Fatalf("unexpected result: %v", err)
		}
	}
	for _, w := range []*Wire{nil, {}} {
		if err := w.CheckpointReady(); err != nil {
			t.Fatal(err)
		}
	}
}
