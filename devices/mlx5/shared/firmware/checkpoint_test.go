// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package firmware

import "testing"

func checkpointController(t *testing.T) *Controller {
	t.Helper()
	c, err := NewController([]uint32{4})
	if err != nil {
		t.Fatal(err)
	}
	return c
}
func TestCheckpointIdleErrorRoundTrip(t *testing.T) {
	c := checkpointController(t)
	c.errorCode = 7
	data, err := c.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	target := checkpointController(t)
	commit, err := target.PrepareRestore(data)
	if err != nil {
		t.Fatal(err)
	}
	commit()
	if target.errorCode != 7 || target.handle != c.handle || target.epoch != c.epoch {
		t.Fatal("idle status changed")
	}
}
func TestCheckpointBusyReadinessDoesNotConsumeReplies(t *testing.T) {
	source := checkpointController(t)
	data, err := source.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	target := checkpointController(t)
	target.pending = Stage
	target.state = 4
	target.Replies <- Reply{Epoch: target.epoch, Operation: Stage}
	for _, check := range []func() error{target.CheckpointReady, func() error { _, err := target.PrepareRestore(data); return err }} {
		err := check()
		if err == nil || err.Error() != "checkpoint requires an idle firmware update session" {
			t.Fatalf("unexpected result: %v", err)
		}
		if target.state != 4 || target.pending != Stage || len(target.Replies) != 1 {
			t.Fatal("readiness mutated firmware session")
		}
	}
}
