// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"testing"
)

// Weave uses the advertised 2^19 bulk counter allocation on real lab ports.
// That is valid hardware state even before any tenant traffic is sent.
func TestCheckpointAdvertisedBulkCounterAllocation(t *testing.T) {
	m, mem, uid, _, _, _, small, _ := counterASOFixture(t)
	pd := m.flowCounters[small].pd
	deallocate := steeringRequest(uid, 16)
	binary.BigEndian.PutUint32(deallocate[8:], small)
	mustCommand(t, m, 0x93a, deallocate)
	base := mustCommand(t, m, 0x939, counterPDRequest(uid, pd, 19))
	const count = 1 << 19
	for _, offset := range []uint32{0, count / 2, count - 1} {
		m.flowCounters[base+offset].packets = uint64(offset) + 7
		m.flowCounters[base+offset].octets = uint64(offset)*64 + 4096
	}
	if err := m.Freeze(t.Context()); err != nil {
		t.Fatal(err)
	}
	data, err := m.SerializeConfiguration()
	if err != nil {
		t.Fatal(err)
	}
	restored := checkpointTarget(t, m, mem)
	if err := restored.Deserialize(data); err != nil {
		t.Fatal(err)
	}
	if len(restored.flowCounters) != count {
		t.Fatalf("restored %d counters, expected %d", len(restored.flowCounters), count)
	}
	for id, original := range m.flowCounters {
		got := restored.flowCounters[id]
		if got == nil || got == original || *got != *original {
			t.Fatalf("counter %d lost allocation identity or values", id)
		}
	}
}
