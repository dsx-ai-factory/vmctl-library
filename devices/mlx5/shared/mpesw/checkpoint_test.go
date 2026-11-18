// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: MIT
package mpesw

import "testing"

func TestCheckpointRejectsActiveController(t *testing.T) {
	for _, c := range []*Controller{nil, {}, {active: true}, {nativeFDB: true}, {vportActive: true}} {
		err := c.CheckpointReady()
		active := c != nil && (c.active || c.nativeFDB || c.vportActive)
		if !active && err != nil {
			t.Fatal(err)
		}
		if active && (err == nil || err.Error() != "checkpoint does not support active multiport configurations") {
			t.Fatalf("unexpected result: %v", err)
		}
	}
}
