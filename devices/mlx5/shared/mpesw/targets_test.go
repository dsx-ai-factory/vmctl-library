// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package mpesw

import (
	"bytes"
	"testing"
)

func TestSiblingTargetsAreAtomicSessionBoundAndRetried(t *testing.T) {
	p := newPair(t)
	targets := []Target{{false, 17, 99}, {true, 65535, 100}}
	if !p.a.SetTargets(targets) {
		t.Fatal("valid snapshot")
	}
	targets[0].Lease = 123 // detached copy
	p.pump()
	if p.b.Target(false, 17) != 99 || p.b.Target(true, 65535) != 100 {
		t.Fatal("wrong or aliased snapshot")
	}
	p.a.targetsDirty = true
	p.a.Poll(p.sendA)
	stale := bytes.Clone(p.ab[0])
	p.ab = nil
	// Malformed partial snapshots cannot erase a previously valid inventory.
	bad := bytes.Clone(stale)
	bad[len(bad)-8] = 0
	clear(bad[len(bad)-8:])
	p.b.Receive("a", bad)
	if p.b.Target(false, 17) != 99 {
		t.Fatal("partial invalid snapshot published")
	}
	p.b.Receive("intruder", stale)
	if p.b.Target(false, 17) != 99 {
		t.Fatal("outsider changed inventory")
	}
	p.full = true
	p.a.SetTargets([]Target{{false, 17, 200}})
	p.pump()
	if !p.a.targetsDirty || p.b.Target(false, 17) != 99 {
		t.Fatal("snapshot lost under queue pressure")
	}
	p.full = false
	p.pump()
	if p.b.Target(false, 17) != 200 || p.b.Target(true, 65535) != 0 {
		t.Fatal("replacement snapshot not atomic")
	}
	p.a.Reset()
	p.a.SetEnabled(true)
	p.pump()
	p.b.Receive("a", stale)
	if p.b.Target(false, 17) != 200 {
		t.Fatal("stale snapshot replaced current session")
	}
	for _, invalid := range [][]Target{{{false, 1, 0}}, {{true, 65536, 1}}, {{false, 0, 1}}, {{false, 1, 1}, {false, 1, 2}}} {
		if p.a.SetTargets(invalid) {
			t.Fatal("invalid inventory accepted")
		}
	}
	p.a.SetTargets(nil)
	p.pump()
	if p.b.Target(false, 17) != 0 {
		t.Fatal("withdrawn target retained")
	}
}
