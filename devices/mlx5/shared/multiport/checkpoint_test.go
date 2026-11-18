// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package multiport

import (
	"bytes"
	"github.com/NVIDIA/vmctl/pkg/device"
	"testing"
)

func TestCheckpointRebindsRootLeasesWithFreshNonceProof(t *testing.T) {
	a, err := NewWire(nil)
	if err != nil {
		t.Fatal(err)
	}
	received := 0
	b, err := NewWire(func([]byte) { received++ })
	if err != nil {
		t.Fatal(err)
	}
	a.Connect("b")
	b.Connect("a")
	var ab, ba [][]byte
	sendA := func(_ string, p []byte) device.SendResult { ab = append(ab, bytes.Clone(p)); return device.SendQueued }
	sendB := func(_ string, p []byte) device.SendResult { ba = append(ba, bytes.Clone(p)); return device.SendQueued }
	pump := func() {
		for range 10 {
			a.Poll(sendA)
			b.Poll(sendB)
			for _, p := range ab {
				b.Receive("a", p)
			}
			ab = nil
			for _, p := range ba {
				a.Receive("b", p)
			}
			ba = nil
		}
	}
	pump()
	b.SetRootReceiver(func(uint32, uint64) byte { return 0 })
	op := a.BindRoot(42)
	pump()
	if status, done := op.Result(); !done || status != 0 {
		t.Fatal("root bind failed")
	}
	token := op.Token()
	sa, err := a.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	sb, err := b.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	old := bytes.Clone(a.packet(3, bytes.Repeat([]byte{1}, 60)))
	oldHello := bytes.Clone(a.packet(1, nil))
	a, err = NewWire(nil)
	if err != nil {
		t.Fatal(err)
	}
	b, err = NewWire(func([]byte) { received++ })
	if err != nil {
		t.Fatal(err)
	}
	ca, err := a.PrepareRestore(sa)
	if err != nil {
		t.Fatal(err)
	}
	cb, err := b.PrepareRestore(sb)
	if err != nil {
		t.Fatal(err)
	}
	ca()
	cb()
	a.Connect("")
	b.Connect("")
	a.Connect("b")
	b.Connect("a")
	b.Receive("a", old)
	b.Receive("a", oldHello)
	if b.restoreCheckpoint == nil {
		t.Fatal("stale hello discarded checkpoint root authority")
	}
	if received != 0 || a.Epoch() != 0 || b.Epoch() != 0 {
		t.Fatal("restore admitted unconfirmed or old traffic")
	}
	pump()
	if a.Epoch() != sa.Generation || b.Epoch() != sb.Generation || a.local == sa.Local || b.local == sb.Local {
		t.Fatal("logical lease epoch or fresh transport nonce lost")
	}
	b.Receive("a", old)
	if received != 0 {
		t.Fatal("old traffic survived fresh checkpoint handshake")
	}
	if a.Send(bytes.Repeat([]byte{2}, 60), sendA) != device.SendQueued {
		t.Fatal("restored wire unavailable")
	}
	pump()
	if received != 1 {
		t.Fatal("fresh restored traffic not delivered")
	}
	b.SetRootReceiver(func(table uint32, seq uint64) byte {
		if table != 0 || seq <= token {
			t.Fatal("root token reused")
		}
		return 0
	})
	op = a.BindRoot(0)
	pump()
	if status, done := op.Result(); !done || status != 0 {
		t.Fatal("restored root could not be released")
	}
	// A subsequent ordinary reset must retain the original invalidation rules.
	b.Reset()
	pump()
	if a.Epoch() == sa.Generation || b.Epoch() == sb.Generation {
		t.Fatal("ordinary reset revived saved lease authority")
	}
}
func TestCheckpointRejectsPendingRootAndMalformedState(t *testing.T) {
	w, err := NewWire(nil)
	if err != nil {
		t.Fatal(err)
	}
	w.rootPending = &RootOperation{}
	if _, err := w.Snapshot(); err == nil || err.Error() != "multiport checkpoint requires completed root operations" {
		t.Fatalf("unexpected pending-root result: %v", err)
	}
	before := w.local
	if _, err := w.PrepareRestore(Checkpoint{Version: 1}); err == nil {
		t.Fatal("malformed checkpoint accepted")
	}
	if w.local != before {
		t.Fatal("invalid checkpoint mutated live wire")
	}
}
