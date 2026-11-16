// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"context"
	"encoding/binary"
	"testing"
)

func TestPCCPriorityQueueProvisionRollback(t *testing.T) {
	p, err := NewProcesses(1, 8, 1<<20, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	id, err := p.Create(7)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Reset()
	if err := p.ProvisionPCCTable(7, id, 2); err != nil {
		t.Fatal(err)
	}
	cq := pccTableBase | 1<<33 | 1<<34
	if err := p.Map(7, id, cq, 4096, Readable, []byte{0x55}); err != nil {
		t.Fatal(err)
	}
	apply := func(PCCProbePriority) error { t.Fatal("provisioning applied an update"); return nil }
	if err := p.ProvisionPCCPriorityQueues(8, id, 1, apply); err != ErrPermission {
		t.Fatal(err)
	}
	if err := p.ProvisionPCCPriorityQueues(7, id, 1, apply); err != ErrRange {
		t.Fatal(err)
	}
	var value [1]byte
	for _, address := range []uint64{pccTableBase | 1<<33, pccTableBase | 1<<34} {
		if err := p.Read(7, id, address, value[:]); err != ErrRange {
			t.Fatal("partial mapping retained", err)
		}
	}
	if err := p.Read(7, id, cq, value[:]); err != nil || value[0] != 0x55 {
		t.Fatal("preexisting mapping lost", err)
	}
	if err := p.Unmap(7, id, cq); err != nil {
		t.Fatal(err)
	}
	if err := p.ProvisionPCCPriorityQueues(7, id, 1, apply); err != nil {
		t.Fatal("rollback did not recover resources", err)
	}
	if err := p.ProvisionPCCPriorityQueues(7, id, 1, apply); err != ErrBusy {
		t.Fatal("live queues replaced", err)
	}
}

func TestPCCPriorityQueueCommitAndReplay(t *testing.T) {
	p, err := NewProcesses(1, 8, 1<<20, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	id, err := p.Create(7)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Reset()
	if err := p.ProvisionPCCTableForApplication(7, id, 2, 2); err != nil {
		t.Fatal(err)
	}
	fail, calls := true, 0
	if err := p.ProvisionPCCPriorityQueues(7, id, 1, func(update PCCProbePriority) error {
		if update != (PCCProbePriority{23, true, 48}) {
			t.Fatal(update)
		}
		if fail {
			return ErrBusy
		}
		calls++
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := p.SetPCCFlowHint(7, id, 0x2001, 23, 10); err != nil {
		t.Fatal(err)
	}
	if err := p.Map(7, id, 0x1000, 4, Executable, []byte{0x73, 0, 0, 0}); err != nil {
		t.Fatal(err)
	}
	base := pccTableBase | uint64(2)<<38
	meta, sq, cq := base|1<<33, base|1<<34, base|1<<33|1<<34
	write := func(address uint64, data []byte) {
		t.Helper()
		if err := p.Write(7, id, address, data); err != nil {
			t.Fatal(err)
		}
	}
	var wqe [128]byte
	binary.BigEndian.PutUint32(wqe[4:], 1<<8|8)
	binary.BigEndian.PutUint32(wqe[12:], 23)
	binary.BigEndian.PutUint32(wqe[20:], 1)
	binary.BigEndian.PutUint32(wqe[88:], 48)
	write(sq, wqe[:])
	write(meta, []byte{1, 0, 0, 0})
	ring := func(app, queue, producer uint64) uint64 {
		t.Helper()
		state := Thread{PC: 0x1000}
		state.X[17], state.X[10], state.X[11], state.X[12] = 11, app, queue, producer
		if err := p.Run(context.Background(), 7, id, &state, 1); err != nil {
			t.Fatal(err)
		}
		return state.X[10]
	}
	var completion [64]byte
	if ring(2, 1, 2) == 0 || calls != 0 {
		t.Fatal("failed apply acknowledged")
	}
	if err := p.Read(7, id, cq, completion[:]); err != nil || completion != ([64]byte{}) {
		t.Fatal("failed apply wrote completion", err)
	}
	fail = false
	if ring(3, 1, 2) == 0 || ring(2, 2, 2) == 0 || ring(2, 1, 4) == 0 || calls != 0 {
		t.Fatal("foreign/out-of-order request admitted")
	}
	if ring(2, 1, 2) != 0 || calls != 1 {
		t.Fatal("valid update failed")
	}
	if err := p.Read(7, id, cq, completion[:]); err != nil {
		t.Fatal(err)
	}
	if binary.BigEndian.Uint32(completion[56:]) != 1 || completion[63] >= 16 {
		t.Fatal("completion layout", completion)
	}
	if ring(2, 1, 2) == 0 || calls != 1 {
		t.Fatal("replay applied")
	}
	if err := p.Write(7, id, cq, make([]byte, 64)); err != ErrPermission {
		t.Fatal("guest forged completion", err)
	}
	for _, address := range []uint64{meta, sq, cq} {
		if err := p.Unmap(7, id, address); err != ErrBusy {
			t.Fatal("queue mapping not pinned", err)
		}
	}
	// Next slot is rejected after the referenced flow has been revoked.
	binary.BigEndian.PutUint16(wqe[1:3], 1)
	write(sq+128, wqe[:])
	write(meta, []byte{2, 0, 0, 0})
	if err := p.ClearPCCFlowHint(7, id, 0x2001); err != nil {
		t.Fatal(err)
	}
	if ring(2, 1, 4) == 0 || calls != 1 {
		t.Fatal("retired flow updated")
	}
	if err := p.ReleasePCCTable(7, id); err != nil {
		t.Fatal(err)
	}
	for _, address := range []uint64{meta, sq, cq} {
		if err := p.Read(7, id, address, completion[:4]); err != ErrRange {
			t.Fatal("queue memory leaked", err)
		}
	}
}
