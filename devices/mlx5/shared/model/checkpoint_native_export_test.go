// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// NativeRDMACheckpointFixture exposes test-only setup and assertions to the
// external test package, which can import the native adapter without a cycle.
func NativeRDMACheckpointFixture(t *testing.T) (source, target *Model, check func()) {
	t.Helper()
	source, mem, _ := packetFixture(t)
	first := &rdmaSend{frames: [][]byte{{1}}, sent: 1, blocks: 1}
	first.control[11] = 8
	second := &rdmaSend{frames: [][]byte{{2}}, blocks: 1, counter: 1}
	second.control[11] = 8
	first.next = second
	q := &rdmaQP{state: 3, send: first, issued: 2}
	qpSet(q.context[:], 0x500, 64, 0x30080)
	qpSet(q.context[:], 0x3e8, 24, 1)
	source.rdmaQPs[23] = q
	binary.BigEndian.PutUint32(mem.data[0x30084:], 2)
	fresh := &memory{data: bytes.Clone(mem.data)}
	target = checkpointTarget(t, source, fresh)
	link := &testLink{}
	target.link = link
	t.Cleanup(func() { source.stopCheckpointTimers(); target.stopCheckpointTimers() })
	return source, target, func() {
		t.Helper()
		if first.failure != 0 || len(first.frames) != 1 || q.state != 3 || source.cqs[1].producer != 0 {
			t.Fatal("capture changed source RDMA execution")
		}
		// Bounded pumping: retirement must not wait for a peer or retry timeout.
		for range 3 {
			if err := target.pumpRDMA(); err != nil {
				t.Fatal(err)
			}
		}
		restored := target.rdmaQPs[23]
		if restored.send != nil || restored.consumer != 2 || restored.state != 6 || target.cqs[1].producer != 2 {
			t.Fatalf("outstanding work did not retire into an errored QP: %+v", restored)
		}
		for i, syndrome := range []byte{0x15, 5} {
			event := fresh.data[0x40000+i*64 : 0x40000+(i+1)*64]
			if event[55] != syndrome || event[63]>>4 != 0xd || binary.BigEndian.Uint16(event[60:]) != uint16(i) {
				t.Fatalf("completion %d: expected syndrome %#x and matching WQE, got %x", i, syndrome, event)
			}
		}
		if len(link.tx) != 0 {
			t.Fatal("restored checkpoint replayed discarded RDMA payloads")
		}
		if mem.data[0x40000+55] != 0 {
			t.Fatal("restore wrote completions through source DMA")
		}
	}
}
