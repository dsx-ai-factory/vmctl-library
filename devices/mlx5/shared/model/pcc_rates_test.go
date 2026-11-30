// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"context"
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"testing"
	"time"
)

func TestPCCDoorbellChangesActualPacketAdmission(t *testing.T) {
	m, mem, link := packetFixture(t)
	p, err := dpa.NewProcesses(1, 4, 4096, 4096)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Reset()
	id, err := p.Create(1)
	if err != nil {
		t.Fatal(err)
	}
	r, err := newPCCRateBinding(1, id, 4)
	if err != nil {
		t.Fatal(err)
	}
	defer r.close()
	m.dpaOutboxes = map[uint32]dpaOutboxResource{4: {owner: 1, process: id, uar: 3, pcc: r}}
	backend := &dpaSendOutbox{model: m, owner: 1, process: id, configuration: 4, uar: 3}
	if err := p.BindUARExtension(1, id, 0, 99); err != nil {
		t.Fatal(err)
	}
	if err := p.AttachOutbox(1, id, 0, backend); err != nil {
		t.Fatal(err)
	}
	// Actual interpreted extension selection and CC MMIO store.
	code := make([]byte, 8)
	binary.LittleEndian.PutUint32(code, 0x73)
	binary.LittleEndian.PutUint32(code[4:], 0x00b63023)
	if err := p.Map(1, id, 0, 8, dpa.Executable, code); err != nil {
		t.Fatal(err)
	}
	thread := &dpa.Thread{}
	thread.X[17], thread.X[10], thread.X[11] = 5, 0, 99
	if err := p.Run(context.Background(), 1, id, thread, 1); err != nil {
		t.Fatal(err)
	}
	a := &rdmaSend{frames: [][]byte{make([]byte, 1000), make([]byte, 1000), make([]byte, 1000)}, blocks: 1}
	q := &rdmaQP{state: 3, send: a, issued: 1}
	m.rdmaQPs[23] = q
	qpSet(q.context[:], 0x500, 64, 0x30080)
	binary.BigEndian.PutUint32(mem.data[0x30084:], 1)
	if err := r.bindFlow(m, 23, 8_000_000); err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1, 0)
	if err := m.pumpRDMAAt(now); err != nil {
		t.Fatal(err)
	}
	if len(link.tx) != 1 {
		t.Fatal("initial packet", len(link.tx))
	}
	// Seed one owned event; packet-to-worker CQ generation is a separate gate.
	if err := r.events.Publish(8, 23, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	thread.X[11], thread.X[12] = uint64(8)<<48|8192, 0x200000340
	if err := p.Run(context.Background(), 1, id, thread, 1); err != nil {
		t.Fatal(err)
	}
	if r.events.Pending() != 0 {
		t.Fatal("event not retired")
	}
	for _, ms := range []int{1, 2, 3} {
		if err := m.pumpRDMAAt(now.Add(time.Duration(ms) * time.Millisecond)); err != nil {
			t.Fatal(err)
		}
		want := 2
		if ms == 3 {
			want = 3
		}
		if len(link.tx) != want {
			t.Fatal("rate not applied to link", ms, len(link.tx))
		}
	}
	if err := backend.ApplyCongestionUpdate(dpa.CongestionUpdate{Token: 8, ReciprocalRate: 4096}); err != dpa.ErrPermission {
		t.Fatal("duplicate accepted", err)
	}
	if err := r.events.Publish(9, 23, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	if err := backend.ApplyCongestionUpdate(dpa.CongestionUpdate{Token: 9, ReciprocalRate: 4096, Probe: true}); err != dpa.ErrPermission || r.events.Pending() != 1 {
		t.Fatal("unrouted probe consumed event", err)
	}
	// Replacing the QP pointer must never redirect an outstanding event.
	replacement := &rdmaQP{state: 3}
	m.rdmaQPs[23] = replacement
	if err := backend.ApplyCongestionUpdate(dpa.CongestionUpdate{Token: 9, ReciprocalRate: 4096}); err != dpa.ErrPermission || replacement.pacer != nil {
		t.Fatal("replacement flow affected", err)
	}
	m.rdmaQPs[23] = q
	m.removePCCFlow(23, q)
	if r.events.Pending() != 0 || q.pacer != nil {
		t.Fatal("flow teardown retained state")
	}
	r.close()
	if err := r.bindFlow(m, 23, 8_000_000); err != dpa.ErrPermission {
		t.Fatal("closed binding revived", err)
	}
}
