// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"testing"
)

// Allocate disjoint SQ and doorbell ranges in the fixture's registered UMEM.
func addHostCopyQP(t *testing.T, m *Model, owner uint16, uar, pd, cq, mid uint32, slot uint64) uint32 {
	t.Helper()
	in := steeringRequest(owner, 272)
	binary.BigEndian.PutUint32(in[28:], pd)
	binary.BigEndian.PutUint32(in[36:], uar)
	in[34], in[196], in[232], in[268] = 2<<3, 3, 0x10, 0x80
	binary.BigEndian.PutUint32(in[148:], cq)
	binary.BigEndian.PutUint32(in[252:], mid)
	binary.BigEndian.PutUint32(in[264:], mid)
	binary.BigEndian.PutUint64(in[256:], slot*512)
	binary.BigEndian.PutUint64(in[184:], 4096+slot*8)
	id := mustCommand(t, m, 0x500, in)
	for op := uint16(0x502); op <= 0x504; op++ {
		in := steeringRequest(owner, 464)
		binary.BigEndian.PutUint32(in[8:], id)
		switch op {
		case 0x502:
			in[26] = 0x18
		case 0x503:
			in[32], in[48], in[172] = 0x7e, 0x80, 0x12
			binary.BigEndian.PutUint32(in[44:], id)
		case 0x504:
			in[56], in[138] = 0xa0, 0xe0
		}
		ownerStatus(t, m, op, in, 16, 0)
	}
	return id
}

func TestHostCopyRejectedWQERetriesAfterCQCredit(t *testing.T) {
	m, mem, owner, uar, sq, _, _, mid := counterASOFixture(t)
	obj := m.objects[resourceKey{0x904, sq}]
	pd, cq := get32(obj.context[48:], "wq", "pd"), get32(obj.context, "sqc", "cqn")
	id := addHostCopyQP(t, m, owner, uar, pd, cq, mid, 0)
	mem.data[0x60003] = 0xff // Unsupported opcode in the first WQE.
	binary.BigEndian.PutUint32(mem.data[0x64004:], 1)
	c := m.cqs[cq]
	c.producer = 1 << c.ring.LogSize
	binary.BigEndian.PutUint32(mem.data[c.doorbell:], 0)
	m.SetNotifier(&eventCount{})
	t.Cleanup(func() {
		if m.rdmaRetry != nil {
			m.rdmaRetry.Stop()
		}
	})
	if err := m.pumpRDMA(); err != nil {
		t.Fatal(err)
	}
	if m.rdmaQPs[id].retired || m.rdmaRetry == nil || c.producer != 1<<c.ring.LogSize {
		t.Fatal("full CQ lost pending rejection or failed to arm retry")
	}
	before := c.producer
	binary.BigEndian.PutUint32(mem.data[c.doorbell:], before)
	if err := m.pumpRDMA(); err != nil || !m.rdmaQPs[id].retired || c.producer != before+1 {
		t.Fatalf("rejection after CQ credit: producer %d error %v", c.producer, err)
	}
	if err := m.pumpRDMA(); err != nil || c.producer != before+1 {
		t.Fatal("repeated rejection completion", err)
	}
}
