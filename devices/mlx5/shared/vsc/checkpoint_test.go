// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package vsc

import (
	"testing"
	"time"
)

func TestCheckpointRejectsBusyDestination(t *testing.T) {
	source := New(0x224)
	data, err := source.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	target := New(0x224)
	target.command = 1
	target.mailbox[0] = 42
	if _, err := target.PrepareRestore(data); err == nil || err.Error() != "checkpoint requires an idle VSC command mailbox" {
		t.Fatalf("unexpected result: %v", err)
	}
	if target.command != 1 || target.mailbox[0] != 42 {
		t.Fatal("rejection changed busy gateway")
	}
}

func TestCheckpointPreservesSemaphoreLifetime(t *testing.T) {
	for _, restore := range []bool{false, true} {
		t.Run(map[bool]string{false: "source", true: "restored"}[restore], func(t *testing.T) {
			g := New(0x224)
			g.checkpointFrozenAt = time.Now().Add(-time.Hour)
			g.icmdActivity = g.checkpointFrozenAt.Add(-time.Second)
			g.flashActivity = g.checkpointFrozenAt.Add(-2 * time.Second)
			g.icmdSemaphore, g.flashSemaphore = 7, 9
			g.mailbox[0] = 42
			if restore {
				data, err := g.Serialize()
				if err != nil {
					t.Fatal(err)
				}
				target := New(0x224)
				commit, err := target.PrepareRestore(data)
				if err != nil {
					t.Fatal(err)
				}
				commit()
				g = target
			}
			g.ResumeCheckpoint()
			g.expireICMD()
			if g.icmdSemaphore != 7 || g.flashSemaphore != 9 || g.mailbox[0] != 42 {
				t.Fatal("pause expired retained mailbox")
			}
			age := time.Since(g.icmdActivity)
			if age < time.Second || age > 2*time.Second {
				t.Fatalf("wrong restored age: %v", age)
			}
			activity := g.icmdActivity
			g.ResumeCheckpoint()
			if !g.icmdActivity.Equal(activity) {
				t.Fatal("repeated resume extended lifetime")
			}
		})
	}
}
