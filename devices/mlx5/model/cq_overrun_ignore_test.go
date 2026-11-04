// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"encoding/binary"
	"testing"

	"github.com/nvidia-dev/vmctl/devices/mlx5/ib/transport"
)

func TestUserCQIgnoreOverrunKernelPinned(t *testing.T) {
	m, mem := newTestModel(t)
	eqn := createTestEQ(t, m)
	uid := steeringUID(t, m)
	uar := mustCommand(t, m, 0x802, steeringRequest(uid, 16))
	in := steeringRequest(uid, 280)
	for name, value := range map[string]uint64{
		"log_cq_size": 2, "uar_page": uint64(uar),
		"c_eqn_or_apu_element": uint64(eqn), "dbr_addr": 0x30000,
	} {
		set(in[16:80], "cqc", name, value)
	}
	// Linux v7.0 mlx5_ib_create_cq sets CQC bit 0xe for the userspace
	// IGNORE_OVERRUN flag. Use its wire bit independently of our field lookup.
	in[17] |= 2
	binary.BigEndian.PutUint64(in[272:], 0x40000)
	id := mustCommand(t, m, 0x400, in)
	cq := m.cqs[id]
	for i := uint16(0); i < 6; i++ {
		if available, err := m.cqAvailable(id); err != nil || !available {
			t.Fatalf("ignore-overrun CQ stopped at %d: %v %v", i, available, err)
		}
		var event [64]byte
		binary.BigEndian.PutUint16(event[60:], i)
		if err := m.completePacket(id, event); err != nil {
			t.Fatal(err)
		}
	}
	if cq.producer != 6 || binary.BigEndian.Uint32(mem.data[0x30000:]) != 0 {
		t.Fatal("overrun stopped producer or changed the guest consumer")
	}
	for slot, want := range []uint16{4, 5, 2, 3} {
		cqe := mem.data[0x40000+slot*64:][:64]
		if got := binary.BigEndian.Uint16(cqe[60:]); got != want || cqe[63]&1 != byte(want/4) {
			t.Fatalf("slot %d: counter=%d owner=%d", slot, got, cqe[63]&1)
		}
	}
	// A lapped consumer can still arm its live CQ and receive a notification.
	var db [8]byte
	binary.BigEndian.PutUint32(db[4:], id)
	if err := m.armCQ(uar, db); err != nil || m.eqs[eqn].producer != 1 || cq.armed {
		t.Fatalf("overrun CQ could not notify: %v", err)
	}
	query := steeringRequest(uid, 16)
	binary.BigEndian.PutUint32(query[8:], id)
	out := firmware(t, m, 0x402, query, 272)
	if out[0] != 0 || out[17]&2 == 0 || get(out[16:80], "cqc", "producer_counter") != 6 {
		t.Fatalf("CQ query lost ignore-overrun state: %x", out)
	}
}

func TestInfiniBandCQIgnoreOverrunKeepsQPAlive(t *testing.T) {
	m, mem, qpn := ibCompletionFixture(t)
	cq := m.cqs[1]
	cq.context[1] |= 2
	cq.producer = 1 << cq.ring.logSize
	if err := m.drainInfiniBandCompletions(); err != nil {
		t.Fatal(err)
	}
	q, err := m.ib.engine.QP(qpn)
	if err != nil || q.State != transport.RTS || m.ib.faultedCQs[1] || m.ib.completion != nil {
		t.Fatalf("ignore-overrun poisoned QP or retained completion: %+v %v", q, err)
	}
	if cq.producer != 17 || binary.BigEndian.Uint16(mem.data[0x4003c:]) != 3 || mem.data[0x4003f]&1 != 1 {
		t.Fatal("completion did not overwrite the wrapped CQ slot")
	}
}
