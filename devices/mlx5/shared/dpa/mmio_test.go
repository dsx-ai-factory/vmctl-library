// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"context"
	"encoding/binary"
	"errors"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dma"
	"testing"
)

type recordingOutbox struct {
	busy     bool
	err      error
	calls    int
	qpn      uint32
	producer uint16
}

func (b *recordingOutbox) Busy() (bool, error) { return b.busy, b.err }
func (b *recordingOutbox) SubmitSend(_ dma.Memory, qpn uint32, producer uint16) error {
	if b.err != nil {
		return b.err
	}
	b.calls++
	b.qpn = qpn
	b.producer = producer
	return nil
}
func TestOutboxMMIOFences(t *testing.T) {
	p := processes(t)
	id, err := p.Create(1)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Map(1, id, 0, 4, Executable, []byte{0x73, 0, 0, 0}); err != nil {
		t.Fatal(err)
	}
	if err := p.BindUARExtension(1, id, 2, 99); err != nil {
		t.Fatal(err)
	}
	thread := &Thread{}
	thread.X[17] = 5
	thread.X[10] = 2
	thread.X[11] = 99
	if err := p.Run(context.Background(), 1, id, thread, 1); err != nil {
		t.Fatal(err)
	}
	memory := processMemory{p.entries[id].memory, p, id, thread}
	var data [8]byte
	if err := memory.Read(outboxBase, data[:]); err != ErrPermission {
		t.Fatal(err)
	}
	backend := &recordingOutbox{busy: true}
	if err := p.AttachOutbox(2, id, 2, backend); err != ErrPermission {
		t.Fatal(err)
	}
	if err := p.AttachOutbox(1, id, 2, backend); err != nil {
		t.Fatal(err)
	}
	if err := p.AttachOutbox(1, id, 2, backend); err != ErrRange {
		t.Fatal(err)
	}
	if err := memory.Read(outboxBase, data[:]); err != nil || binary.LittleEndian.Uint64(data[:]) != 1 {
		t.Fatal(err, data)
	}
	binary.LittleEndian.PutUint64(data[:], uint64(0x123456)<<32|0xfffe)
	if err := memory.Write(outboxBase+0x1c0, data[:]); err != nil {
		t.Fatal(err)
	}
	if backend.calls != 1 || backend.qpn != 0x123456 || backend.producer != 0xfffe {
		t.Fatal(backend)
	}
	for _, v := range []uint64{1 << 16, 1 << 56} {
		binary.LittleEndian.PutUint64(data[:], v)
		if err := memory.Write(outboxBase+0x1c0, data[:]); err != ErrRange {
			t.Fatal(err)
		}
	}
	if err := memory.Read(outboxBase-4, data[:]); err != ErrRange {
		t.Fatal(err)
	}
	if err := memory.Read(outboxBase, data[:4]); err != ErrRange {
		t.Fatal(err)
	}
	if err := memory.Fetch(outboxBase, data[:]); err != ErrPermission {
		t.Fatal(err)
	}
	if _, err := memory.swap(outboxBase, 8, 0); err != ErrPermission {
		t.Fatal(err)
	}
	backend.err = errors.New("queue full")
	binary.LittleEndian.PutUint64(data[:], 1)
	if err := memory.Write(outboxBase+0x1c0, data[:]); err != backend.err || backend.calls != 1 {
		t.Fatal(err, backend.calls)
	}
	if err := p.UnbindUARExtension(1, id, 2); err != nil {
		t.Fatal(err)
	}
	if err := memory.Write(outboxBase+0x1c0, data[:]); err != ErrPermission {
		t.Fatal(err)
	}
}

type recordingCQOutbox struct {
	recordingOutbox
	cqn, consumer uint32
	arms          int
}

func (b *recordingCQOutbox) ArmCQ(cqn, consumer uint32) error {
	b.cqn = cqn
	b.consumer = consumer
	b.arms++
	return nil
}
func TestPublicCQDoorbellInstructions(t *testing.T) {
	p, err := NewProcesses(1, 2, 64, 64)
	if err != nil {
		t.Fatal(err)
	}
	id, err := p.Create(1)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Map(1, id, 0, 4, Executable, []byte{0x73, 0, 0, 0}); err != nil {
		t.Fatal(err)
	}
	// Exact public SPCX HAL bytes at 0x400137a8: poll busy, PACK(qnum,ci),
	// write eight bytes at 0x200000100, return.
	code := []byte{0x13, 0x16, 0x10, 0x2a, 0x14, 0x62, 0x85, 0x8a, 0xf5, 0xfe, 0x33, 0xc5, 0xa5, 0x08, 0x93, 0x05, 0x00, 0x10, 0x93, 0x95, 0x15, 0x2a, 0x88, 0xe1, 0x82, 0x80}
	if err := p.Map(1, id, 0x400137a8, uint64(len(code)), Executable, code); err != nil {
		t.Fatal(err)
	}
	if err := p.BindUARExtension(1, id, 0, 0); err != nil {
		t.Fatal(err)
	}
	b := &recordingCQOutbox{}
	if err := p.AttachOutbox(1, id, 0, b); err != nil {
		t.Fatal(err)
	}
	thread := &Thread{}
	thread.X[17] = 5
	if err := p.Run(context.Background(), 1, id, thread, 1); err != nil {
		t.Fatal(err)
	}
	thread.PC = 0x400137a8
	thread.X[10] = 0x123456
	thread.X[11] = 7
	thread.X[1] = 0x400137c2
	if err := p.Run(context.Background(), 1, id, thread, 9); err != nil {
		t.Fatal(err)
	}
	if b.arms != 1 || b.cqn != 7 || b.consumer != 0x123456 || thread.PC != 0x400137c2 {
		t.Fatal(b, thread.PC)
	}
	memory := processMemory{p.entries[id].memory, p, id, thread}
	var data [8]byte
	for _, value := range []uint64{1 << 24, 1 << 56} {
		binary.LittleEndian.PutUint64(data[:], value)
		if err := memory.Write(outboxBase+0x100, data[:]); err != ErrRange {
			t.Fatal(err)
		}
	}
	if b.arms != 1 {
		t.Fatal("invalid CQ doorbell reached backend")
	}
}

type recordingCongestionOutbox struct {
	recordingOutbox
	update CongestionUpdate
}

func (b *recordingCongestionOutbox) ApplyCongestionUpdate(u CongestionUpdate) error {
	if b.err != nil {
		return b.err
	}
	b.calls++
	b.update = u
	return nil
}
func TestCongestionDoorbellFences(t *testing.T) {
	p := processes(t)
	id, err := p.Create(1)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Map(1, id, 0, 4, Executable, []byte{0x73, 0, 0, 0}); err != nil {
		t.Fatal(err)
	}
	if err := p.BindUARExtension(1, id, 2, 99); err != nil {
		t.Fatal(err)
	}
	state := &Thread{}
	state.X[17], state.X[10], state.X[11] = 5, 2, 99
	if err := p.Run(context.Background(), 1, id, state, 1); err != nil {
		t.Fatal(err)
	}
	b := &recordingCongestionOutbox{}
	if err := p.AttachOutbox(1, id, 2, b); err != nil {
		t.Fatal(err)
	}
	m := processMemory{p.entries[id].memory, p, id, state}
	var data [8]byte
	raw := uint64(0x1234)<<48 | 2<<36 | 1<<32 | 2048
	binary.LittleEndian.PutUint64(data[:], raw)
	if err := m.Write(outboxBase+0x340, data[:]); err != nil {
		t.Fatal(err)
	}
	if b.update != (CongestionUpdate{Token: 0x1234, ReciprocalRate: 2048, Probe: true, ProbeSlot: 2}) || b.calls != 1 {
		t.Fatal(b)
	}
	for _, bit := range []uint{33, 34, 35, 38, 47} {
		binary.LittleEndian.PutUint64(data[:], raw|1<<bit)
		if err := m.Write(outboxBase+0x340, data[:]); err != ErrRange {
			t.Fatal(bit, err)
		}
	}
	binary.LittleEndian.PutUint64(data[:], raw)
	if err := m.Write(outboxBase+0x348, data[:]); err != ErrRange {
		t.Fatal("extended command accepted", err)
	}
	if err := m.Write(outboxBase+0x340, data[:4]); err != ErrRange {
		t.Fatal(err)
	}
	b.err = ErrBusy
	if err := m.Write(outboxBase+0x340, data[:]); err != ErrBusy || b.calls != 1 {
		t.Fatal(err, b.calls)
	}
	if err := p.UnbindUARExtension(1, id, 2); err != nil {
		t.Fatal(err)
	}
	if err := p.BindUARExtension(1, id, 2, 99); err != nil {
		t.Fatal(err)
	}
	if err := p.AttachOutbox(1, id, 2, b); err != nil {
		t.Fatal(err)
	}
	if err := m.Write(outboxBase+0x340, data[:]); err != ErrPermission {
		t.Fatal("revoked backend reachable", err)
	}
}
