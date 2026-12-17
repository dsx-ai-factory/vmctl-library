// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package main

import (
	"context"
	"testing"
)

func TestCheckpointQuiescesAndReacquiresPolicyWatcher(t *testing.T) {
	active, starts, stops := true, 0, 0
	c := &policyCheckpoint{stop: func() { active = false; stops++ }, start: func() { active = true; starts++ }}
	if err := c.Freeze(t.Context()); err != nil {
		t.Fatal(err)
	}
	if active || stops != 1 {
		t.Fatal("watcher not joined")
	}
	data, err := c.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Deserialize(data); err != nil {
		t.Fatal(err)
	}
	if active || starts != 0 {
		t.Fatal("deserialization started policy")
	}
	if err := c.Resume(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !active || starts != 1 {
		t.Fatal("resume did not reacquire watcher")
	}
	if err := c.Resume(t.Context()); err != nil {
		t.Fatal(err)
	}
	if starts != 1 {
		t.Fatal("duplicate watcher started")
	}
}
func TestCheckpointCancellationAndVersionFailClosed(t *testing.T) {
	stopped := false
	c := &policyCheckpoint{stop: func() { stopped = true }, start: func() { t.Fatal("started on cancelled resume") }}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := c.Freeze(ctx); err == nil || stopped {
		t.Fatal("cancelled freeze changed watcher")
	}
	if err := c.Resume(ctx); err == nil {
		t.Fatal("cancelled resume accepted")
	}
	for _, bad := range []string{`{"version":2}`, `{"version":1,"discard_power_state":true}`, `{"version":1} {}`} {
		if err := c.Deserialize([]byte(bad)); err == nil {
			t.Fatal("accepted invalid checkpoint", bad)
		}
	}
}
