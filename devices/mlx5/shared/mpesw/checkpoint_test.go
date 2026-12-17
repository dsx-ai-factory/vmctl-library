// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package mpesw

import (
	"bytes"
	"testing"
)

func TestCheckpointFreshSessionsRetainLogicalLeaseAndRejectReplay(t *testing.T) {
	source := newPair(t)
	source.a.SetTargets([]Target{{ID: 1, Lease: 99}})
	source.b.SetTargets([]Target{{Deliver: true, ID: 2, Lease: 100}})
	source.pump()
	source.a.Send(testPacket(), source.sendA)
	stale := bytes.Clone(source.ab[0])
	a, err := source.a.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	b, err := source.b.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	fresh := newPair(t)
	fresh.received = nil
	for _, item := range []struct {
		peer  *Peer
		saved Checkpoint
	}{{fresh.a, a}, {fresh.b, b}} {
		commit, err := item.peer.PrepareRestore(item.saved)
		if err != nil {
			t.Fatal(err)
		}
		commit()
	}
	fresh.a.Connect("b")
	fresh.b.Connect("a")
	fresh.b.Receive("a", stale)
	if len(fresh.received) != 0 {
		t.Fatal("old packet accepted before handshake")
	}
	// Retry after control queue pressure without reverting to old epochs.
	fresh.full = true
	fresh.pump()
	fresh.full = false
	fresh.pump()
	if !fresh.a.Enabled() || !fresh.b.Enabled() {
		t.Fatal("checkpoint handshake did not complete")
	}
	if fresh.a.epoch == a.Local || fresh.b.epoch == b.Local {
		t.Fatal("reused saved transport nonce")
	}
	x, y := fresh.a.Session()
	if [2]uint64{x, y} != a.Logical {
		t.Fatal("lost logical forwarding lease")
	}
	if fresh.a.Target(true, 2) != 100 || fresh.b.Target(false, 1) != 99 {
		t.Fatal("lost target inventory")
	}
	fresh.b.Receive("a", stale)
	if len(fresh.received) != 0 {
		t.Fatal("old packet accepted after handshake")
	}
	if !fresh.a.Send(testPacket(), fresh.sendA) {
		t.Fatal("new session cannot send")
	}
	fresh.pump()
	if len(fresh.received) != 1 {
		t.Fatal("fresh packet not delivered")
	}
	fresh.a.Reset()
	fresh.a.SetEnabled(true)
	fresh.pump()
	x, y = fresh.a.Session()
	if [2]uint64{x, y} == a.Logical {
		t.Fatal("normal reset retained checkpoint authority")
	}
}

func TestCheckpointRejectsPendingModeWithoutRevokingSource(t *testing.T) {
	p := newPair(t)
	m, err := p.a.ConfigureMode(true, func(bool) byte { return 0 }, func() {})
	if err != nil {
		t.Fatal(err)
	}
	if !m.Begin(true, true) {
		t.Fatal("begin")
	}
	if _, err = p.a.Snapshot(); err == nil {
		t.Fatal("captured unfinished mode transition")
	}
	if !m.waiting || !m.active {
		t.Fatal("failed capture changed source mode")
	}
}
