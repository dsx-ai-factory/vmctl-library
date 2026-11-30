// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"testing"
)

func TestDPAThreadMailboxLifecycle(t *testing.T) {
	m, mem, uid, _, _, key, _, _ := counterASOFixture(t)
	raw := mailboxDPAImage()
	// Real guest code: store42 through the supplied pointer, then reschedule.
	instructions := []uint32{0x02a00593, 0x00b53023, 0x00000513, 0x00000893, 0x00000073}
	binary.LittleEndian.PutUint64(raw[96:], uint64(len(instructions)*4))
	binary.LittleEndian.PutUint64(raw[104:], 32)
	for i, ins := range instructions {
		binary.LittleEndian.PutUint32(raw[128+i*4:], ins)
	}
	if err := mem.Write(0x60000, raw); err != nil {
		t.Fatal(err)
	}
	process := hwsRequest(uid, dpa.ProcessObject, 0, 272)
	binary.BigEndian.PutUint32(process[32:], key)
	binary.BigEndian.PutUint32(process[36:], uint32(len(raw)))
	binary.BigEndian.PutUint64(process[40:], 0x100000000)
	pid := mustCommand(t, m, dpa.CreateObject, process)
	allocation := hwsRequest(uid, dpa.MemoryObject, 0, 80)
	binary.BigEndian.PutUint32(allocation[32:], pid)
	mid := mustCommand(t, m, dpa.CreateObject, allocation)
	reply := ownerStatus(t, m, dpa.QueryObject, hwsRequest(uid, dpa.MemoryObject, mid, 16), 80, 0)
	address := binary.BigEndian.Uint64(reply[40:])
	create := hwsRequest(uid, dpa.ThreadObject, 0, 144)
	binary.BigEndian.PutUint32(create[32:], pid)
	binary.BigEndian.PutUint64(create[40:], 0x40000000)
	binary.BigEndian.PutUint64(create[48:], 123)
	binary.BigEndian.PutUint64(create[72:], address)
	invalid := append([]byte(nil), create...)
	binary.BigEndian.PutUint64(invalid[72:], 0x40000000)
	ownerStatus(t, m, dpa.CreateObject, invalid, 16, 3)
	if m.nextDPAThreadID != 0 {
		t.Fatal("failed thread consumed ID")
	}
	tid := mustCommand(t, m, dpa.CreateObject, create)
	state := m.dpaThreads[tid].state
	ownerStatus(t, m, dpa.DestroyObject, hwsRequest(uid, dpa.MemoryObject, mid, 16), 16, 6)
	if state.Retired != 0 || state.X[10] != 123 {
		t.Fatal("thread ran at creation")
	}
	var header [40]byte
	if err := m.dpaProcesses.Read(uid, m.dpaProcessIDs[pid], state.X[4], header[:]); err != nil || binary.LittleEndian.Uint64(header[32:]) != address {
		t.Fatal(err, header)
	}
	other := steeringUID(t, m)
	ownerStatus(t, m, dpa.DestroyObject, hwsRequest(other, dpa.ThreadObject, tid, 16), 16, 5)
	ownerStatus(t, m, dpa.DestroyObject, hwsRequest(uid, dpa.ProcessObject, pid, 16), 16, 6)
	query := func(want byte, admin byte, argument uint64) {
		t.Helper()
		out := ownerStatus(t, m, dpa.QueryObject, hwsRequest(uid, dpa.ThreadObject, tid, 16), 144, 0)
		if out[59] != want || out[58] != admin || binary.BigEndian.Uint16(out[68:]) != uint16(tid) || binary.BigEndian.Uint32(out[32:]) != pid || binary.BigEndian.Uint64(out[40:]) != 0x40000000 || binary.BigEndian.Uint64(out[48:]) != argument || binary.BigEndian.Uint64(out[72:]) != address {
			t.Fatalf("thread query: %x", out)
		}
	}
	query(0, 0, 123)
	ownerStatus(t, m, dpa.QueryObject, hwsRequest(other, dpa.ThreadObject, tid, 16), 144, 5)
	start := hwsRequest(uid, dpa.ThreadObject, tid, 144)
	binary.BigEndian.PutUint64(start[16:], 3)
	binary.BigEndian.PutUint64(start[48:], address)
	binary.BigEndian.PutUint32(start[56:], 0x100)
	ownerStatus(t, m, 0xa01, start, 16, 0)
	if err := m.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	if state.Retired != 0 {
		t.Fatal("enabled thread executed before notification")
	}
	if err := m.notifyDPAThread(uid, tid); err != nil {
		t.Fatal(err)
	}
	if state.Retired != 0 {
		t.Fatal("mailbox executed inline")
	}
	query(1, 1, address)
	ownerStatus(t, m, 0xa01, start, 16, 6)
	if err := m.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	query(1, 1, address) // Rescheduling waits for a trigger without disabling the thread.
	var written [8]byte
	if err := m.dpaProcesses.Read(uid, m.dpaProcessIDs[pid], address, written[:]); err != nil || binary.LittleEndian.Uint64(written[:]) != 42 || state.Retired != 5 {
		t.Fatal(err, written, state.Retired)
	}
	ownerStatus(t, m, 0xa01, start, 16, 0)
	if err := m.notifyDPAThread(uid, tid); err != nil {
		t.Fatal(err)
	}
	if err := m.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	if state.Retired != 10 {
		t.Fatal("thread failed to restart", state.Retired)
	}
	// A real armed DPA CQ completion wakes the waiting thread through FIFO.
	dumem, base, _, err := m.dpaProcesses.DUMEM(uid, m.dpaProcessIDs[pid])
	if err != nil {
		t.Fatal(err)
	}
	uar := hwsRequest(uid, dpa.UARObject, 0, 80)
	binary.BigEndian.PutUint32(uar[36:], pid)
	uarID := mustCommand(t, m, dpa.CreateObject, uar)
	cqCreate := steeringRequest(uid, 272)
	cqCreate[16] = 3
	set(cqCreate[16:80], "cqc", "st", 9)
	binary.BigEndian.PutUint32(cqCreate[20:], dumem)
	set(cqCreate[16:80], "cqc", "uar_page", uint64(uarID))
	binary.BigEndian.PutUint32(cqCreate[36:], tid)
	binary.BigEndian.PutUint64(cqCreate[72:], address-base+512)
	binary.BigEndian.PutUint64(cqCreate[80:], address-base+1024)
	cqCreate[92] = 0x80
	cqn := mustCommand(t, m, 0x400, cqCreate)
	if err := m.notifyDPAThread(other, tid); err != dpa.ErrPermission {
		t.Fatal(err)
	}
	if err := m.completePacket(cqn, [64]byte{}); err != nil {
		t.Fatal(err)
	}
	if state.Retired != 10 || m.cqs[cqn].armed {
		t.Fatal("notification ran inline or stayed armed")
	}
	if err := m.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	if state.Retired != 15 {
		t.Fatal("completion did not wake thread", state.Retired)
	}
	// Outbox CQ rearming must notice an already published completion.
	outbox := hwsRequest(uid, dpa.OutboxObject, 0, 80)
	binary.BigEndian.PutUint32(outbox[32:], pid)
	binary.BigEndian.PutUint32(outbox[36:], uarID)
	binary.BigEndian.PutUint32(outbox[40:], 3)
	outboxID := mustCommand(t, m, dpa.CreateObject, outbox)
	backend := &dpaSendOutbox{model: m, owner: uid, process: m.dpaProcessIDs[pid], configuration: outboxID, uar: uarID}
	if err := backend.ArmCQ(cqn, 0); err != nil {
		t.Fatal(err)
	}
	if err := m.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	if state.Retired != 20 || m.cqs[cqn].armed || backend.pending {
		t.Fatal("CQ rearm lost pending completion", state.Retired)
	}
	ownerStatus(t, m, dpa.DestroyObject, hwsRequest(uid, dpa.OutboxObject, outboxID, 16), 16, 0)
	// Notifications while runnable coalesce into one subsequent entry.
	if err := m.notifyDPAThread(uid, tid); err != nil {
		t.Fatal(err)
	}
	for n := 0; n < 3; n++ {
		if err := m.notifyDPAThread(uid, tid); err != nil {
			t.Fatal(err)
		}
	}
	if err := m.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	if state.Retired != 30 {
		t.Fatal("lost or duplicated pending wake", state.Retired)
	}
	cqDelete := steeringRequest(uid, 16)
	binary.BigEndian.PutUint32(cqDelete[8:], cqn)
	ownerStatus(t, m, 0x401, cqDelete, 16, 0)
	ownerStatus(t, m, dpa.DestroyObject, hwsRequest(uid, dpa.UARObject, uarID, 16), 16, 0)
	// A queued start destroyed before dispatch cannot execute stale backing.
	ownerStatus(t, m, 0xa01, start, 16, 0)
	if err := m.notifyDPAThread(uid, tid); err != nil {
		t.Fatal(err)
	}

	ownerStatus(t, m, dpa.DestroyObject, hwsRequest(uid, dpa.ThreadObject, tid, 16), 16, 0)
	if err := m.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	if state.Retired != 30 {
		t.Fatal("destroyed queued thread ran")
	}
	if err := m.dpaProcesses.Read(uid, m.dpaProcessIDs[pid], state.X[4], header[:]); err == nil {
		t.Fatal("thread backing leaked")
	}
	next := mustCommand(t, m, dpa.CreateObject, create)
	if next <= tid {
		t.Fatal(next, tid)
	}
	// Exhaustion must fail before allocating stack backing or truncating the IRQ.
	m.nextDPAThreadID = 0xffff
	ownerStatus(t, m, dpa.CreateObject, create, 16, 0xf)
	m.nextDPAThreadID = next
	m.resetResources()
	if len(m.dpaThreads) != 0 || m.nextDPAThreadID != next {
		t.Fatal("reset lifecycle")
	}
}
