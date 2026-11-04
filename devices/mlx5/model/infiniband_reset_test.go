// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"

	"github.com/nvidia-dev/vmctl/devices/mlx5/ib/transport"
)

func TestInfiniBandFunctionResetRevokesDMAAndReinitializes(t *testing.T) {
	m, mem := ibFirmwareFixture(t, 0x8710)
	identity := m.ib.port.Snapshot()
	for cycle := 0; cycle < 3; cycle++ {
		qpn := ibCreateQP(t, m, 2, false)
		ibReadyQP(t, m, qpn, 9, 2)
		request := transport.SendRequest{WorkID: 13, Operation: transport.Send,
			Inline: []byte("before reset"), Signaled: true, DestinationQPN: 9, DestinationLID: 2}
		if err := m.ib.engine.PostSend(qpn, request); err != nil {
			t.Fatal(err)
		}
		// Keep one unpublished CQE in the adapter and another in the engine.
		mem.failRead = 0x30000
		if err := m.drainInfiniBandCompletions(); !errors.Is(err, errMemory) {
			t.Fatalf("retain pre-reset completion: %v", err)
		}
		if m.ib.completion == nil {
			t.Fatal("missing unpublished completion")
		}
		if err := m.ib.engine.PostSend(qpn, request); err != nil {
			t.Fatal(err)
		}
		m.notifyEQ(&eventQueue{vector: 227, producer: 1, armed: true})
		before := bytes.Clone(mem.data)
		m.Reset()
		mem.failRead = ^uint64(0)
		for word := uint32(0); word < 4; word++ {
			if pending := m.MSIXPendingWord(word); pending != 0 {
				t.Fatalf("reset retained interrupt word %d: %#x", word, pending)
			}
		}
		if err := (infiniBandMemory{m}).Write(1, 0x144, 0x70000, []byte("stale key"), true); err == nil {
			t.Fatal("pre-reset memory key remained writable")
		}
		if err := m.ib.engine.PostSend(qpn, request); err == nil {
			t.Fatal("pre-reset QP remained usable")
		}
		for wake := 0; wake < 3; wake++ {
			if err := m.HandleEvents(); err != nil {
				t.Fatal(err)
			}
		}
		if !bytes.Equal(before, mem.data) {
			t.Fatal("reset or a stale wakeup wrote guest memory")
		}
		after := m.ib.port.Snapshot()
		if after.NodeGUID != identity.NodeGUID || after.PortGUID != identity.PortGUID || after.SystemGUID != identity.SystemGUID {
			t.Fatal("function reset changed board identity")
		}

		// A fresh driver allocates the same object numbers and memory. Old
		// completions must not be published into these replacement queues.
		clear(mem.data)
		ibInitializeFirmwareFixture(t, m)
		if err := m.drainInfiniBandCompletions(); err != nil {
			t.Fatal(err)
		}
		if m.cqs[1].producer != 0 || !bytes.Equal(mem.data[0x40000:0x40040], make([]byte, 64)) {
			t.Fatal("pre-reset completion reached replacement CQ")
		}
		fresh := ibCreateQP(t, m, 2, false)
		if fresh != qpn {
			t.Fatalf("fixture did not reuse QPN: %d, want %d", fresh, qpn)
		}
		ibReadyQP(t, m, fresh, 9, 2)
		request.WorkID = 41
		if err := m.ib.engine.PostSend(fresh, request); err != nil {
			t.Fatal(err)
		}
		if err := m.drainInfiniBandCompletions(); err != nil {
			t.Fatal(err)
		}
		if m.cqs[1].producer != 1 || binary.BigEndian.Uint16(mem.data[0x4003c:]) != 41 {
			t.Fatalf("fresh completion failed: %x", mem.data[0x40000:0x40040])
		}
		payload := []byte("new registration")
		if err := (infiniBandMemory{m}).Write(1, 0x144, 0x70000, payload, true); err != nil {
			t.Fatalf("fresh registered memory: %v", err)
		}
		if !bytes.Equal(mem.data[0x70000:0x70000+len(payload)], payload) {
			t.Fatal("fresh DMA content mismatch")
		}
		m.Reset()
		clear(mem.data)
		ibInitializeFirmwareFixture(t, m)
	}
}

func TestInfiniBandFunctionResetDiscardsBackpressuredWrite(t *testing.T) {
	a, am, b, bm, aq, bq := ibPair(t, 0)
	ibPump(t, a, b)
	link := a.ib.link.(*ibTestCable)
	link.full = true
	ibSessionPost(t, a, aq, transport.SendRequest{Operation: transport.Write,
		Inline: []byte("retired DMA"), RemoteAddress: 0x70000, RemoteKey: 0x144})
	if err := a.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	if a.ib.pending == nil {
		t.Fatal("missing backpressured packet")
	}
	before := bytes.Clone(bm.data)
	a.Reset()
	link.full = false
	ibPump(t, a, b)
	if !bytes.Equal(before, bm.data) {
		t.Fatal("function reset transmitted retired work to the peer")
	}
	clear(am.data)
	ibInitializeFirmwareFixture(t, a)
	ibActivate(t, a, 1)
	fresh := ibCreateQP(t, a, 0, false)
	if fresh != aq {
		t.Fatalf("fixture did not reuse QPN: %d, want %d", fresh, aq)
	}
	ibReadyQP(t, a, fresh, bq, 2)
	// Deliver the peer's periodic snapshot without waiting for wall time.
	// Cable generation/reconnect behavior is covered by the cable tests;
	// this fixture isolates pending model work across resource reuse.
	b.ib.sessions.dirty = true
	ibPump(t, a, b)
	if !bytes.Equal(before, bm.data) {
		t.Fatal("reinitializing the function transmitted retired work")
	}
	payload := []byte("fresh remote DMA")
	ibSessionPost(t, a, fresh, transport.SendRequest{Operation: transport.Write,
		Inline: payload, RemoteAddress: 0x70000, RemoteKey: 0x144, Signaled: true})
	ibPump(t, a, b)
	if !bytes.Equal(bm.data[0x70000:0x70000+len(payload)], payload) || a.cqs[1].producer != 1 {
		t.Fatal("new transfer did not complete after function reset")
	}
}
