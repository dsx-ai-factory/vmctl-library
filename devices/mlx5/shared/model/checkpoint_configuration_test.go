// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func configurationRoundTrip(t *testing.T, m *Model, mem *memory) (*Model, *memory, *testLink) {
	t.Helper()
	if err := m.Freeze(t.Context()); err != nil {
		t.Fatal(err)
	}
	data, err := m.SerializeConfiguration()
	if err != nil {
		t.Fatal(err)
	}
	fresh := &memory{data: bytes.Clone(mem.data)}
	target := checkpointTarget(t, m, fresh)
	link := &testLink{}
	target.link = link
	if err := target.Deserialize(data); err != nil {
		t.Fatal(err)
	}
	if err := m.Resume(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := target.Resume(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { m.stopCheckpointTimers(); target.stopCheckpointTimers() })
	return target, fresh, link
}

func TestCheckpointConfigurationDropsUDPayloadPreservesQueues(t *testing.T) {
	m, mem, link, id := udFixture(t)
	postUDSend(m, mem, id, true)
	postUDReceive(mem, 0, 100, 0x144)
	link.blocked = true
	if err := m.pumpRDMA(); err != nil {
		t.Fatal(err)
	}
	original := m.rdmaQPs[id]
	if original.send == nil || len(original.send.frames) != 1 {
		t.Fatal("fixture lacks buffered datagram")
	}
	wantContext, wantRing := original.context, original.ring
	target, _, freshLink := configurationRoundTrip(t, m, mem)
	q := target.rdmaQPs[id]
	if q.context != wantContext || q.ring.LogSize != wantRing.LogSize || q.ud == nil || len(target.cqs) != len(m.cqs) {
		t.Fatal("queue configuration lost")
	}
	if q.send == nil || len(q.send.frames) != 0 || q.send.failure == 0 {
		t.Fatal("buffered datagram not replaced by CQ retirement")
	}
	if len(original.send.frames) != 1 || original.send.failure != 0 {
		t.Fatal("source state changed by capture")
	}
	if err := target.pumpRDMA(); err != nil {
		t.Fatal(err)
	}
	if len(freshLink.tx) != 0 || q.send != nil || target.cqs[1].producer != 1 {
		t.Fatal("restore replayed a datagram or lost its completion")
	}
}

func TestCheckpointConfigurationRetiresAcceptedUDWithoutPayload(t *testing.T) {
	m, mem, link, id := udFixture(t)
	postUDSend(m, mem, id, true)
	m.cqs[1].producer = 4
	if err := m.pumpRDMA(); err != nil {
		t.Fatal(err)
	}
	if len(link.tx) != 1 || m.rdmaQPs[id].send == nil || !m.rdmaQPs[id].send.acknowledged {
		t.Fatal("fixture lacks pending successful completion")
	}
	target, fresh, newLink := configurationRoundTrip(t, m, mem)
	if len(target.rdmaQPs[id].send.frames) != 0 {
		t.Fatal("accepted payload retained")
	}
	binary.BigEndian.PutUint32(fresh.data[0x30000:], 4)
	if err := target.pumpRDMA(); err != nil {
		t.Fatal(err)
	}
	if len(newLink.tx) != 0 || target.cqs[1].producer != 5 || target.rdmaQPs[id].send != nil {
		t.Fatal("accepted send replayed or completion lost")
	}
}

func TestCheckpointConfigurationDropsEthernetBatchPreservesCompletion(t *testing.T) {
	m, mem, sq, _ := sendReuseFixture(t, 64054, 8948)
	for key, obj := range m.objects {
		if obj == sq {
			delete(m.objects, key)
		}
	}
	m.objects[resourceKey{0x904, 1}] = sq
	link := &partialSendLink{limit: 2}
	m.SetPacketLink(link)
	postReuseSend(mem, sq)
	if done, err := m.transmit(1, sq); err != nil || done || len(sq.pending) < 3 {
		t.Fatal("fixture lacks buffered Ethernet batch", err)
	}
	target, _, newLink := configurationRoundTrip(t, m, mem)
	restored := target.objects[resourceKey{0x904, 1}]
	if restored.pending == nil || len(restored.pending) != 0 || len(restored.pendingTX) != 0 || len(sq.pending) < 3 {
		t.Fatal("packet buffers persisted or source changed")
	}
	if done, err := target.transmit(1, restored); err != nil || !done {
		t.Fatal("dropped batch failed to retire", err)
	}
	if len(newLink.tx) != 0 || target.cqs[1].producer != 1 || restored.consumer != 1 {
		t.Fatal("old Ethernet frames replayed or completion lost")
	}
}
