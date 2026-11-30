// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"testing"
)

func TestDPAProcessExitEventBackpressure(t *testing.T) {
	m, mem, uid, _, _, key, _, _ := counterASOFixture(t)
	raw := mailboxDPAImage()
	binary.LittleEndian.PutUint64(raw[96:], 12)
	binary.LittleEndian.PutUint64(raw[104:], 32)
	for i, ins := range []uint32{0x00700513, 0x00400893, 0x00000073} {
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
	create := hwsRequest(uid, dpa.ThreadObject, 0, 144)
	binary.BigEndian.PutUint32(create[32:], pid)
	binary.BigEndian.PutUint64(create[40:], 0x40000000)
	binary.BigEndian.PutUint64(create[72:], binary.BigEndian.Uint64(reply[40:]))
	tid := mustCommand(t, m, dpa.CreateObject, create)
	eqID := byte(80)
	eq := &eventQueue{Pages: []uint64{0x20000}, PageShift: 12, LogSize: 2, vector: 3}
	m.eqs[eqID] = eq
	eq.mask[0] = 1 << 0x27
	eq.producer = 4
	eq.armed = true
	second := *eq
	second.producer = 0
	second.Pages = []uint64{0x21000}
	m.eqs[eqID+1] = &second
	start := hwsRequest(uid, dpa.ThreadObject, tid, 144)
	binary.BigEndian.PutUint64(start[16:], 3)
	binary.BigEndian.PutUint32(start[56:], 0x100)
	ownerStatus(t, m, 0xa01, start, 16, 0)
	if err := m.notifyDPAThread(uid, tid); err != nil {
		t.Fatal(err)
	}
	if again, err := m.runDPAThread(tid); err != nil || again {
		t.Fatal(again, err)
	}
	query := ownerStatus(t, m, dpa.QueryObject, hwsRequest(uid, dpa.ProcessObject, pid, 16), 272, 0)
	if query[27] != 7 {
		t.Fatal("exit status", query[27])
	}
	if err := m.flushDPAProcessEvents(); err != nil {
		t.Fatal(err)
	}
	if len(m.dpaProcessEvents) != 1 || second.producer != 1 || eq.producer != 4 {
		t.Fatal("event pressure")
	}
	if mem.data[0x21001] != 0x27 || binary.BigEndian.Uint16(mem.data[0x21022:]) != dpa.ProcessObject || binary.BigEndian.Uint32(mem.data[0x21024:]) != pid {
		t.Fatal("wrong object change payload")
	}
	eq.consumer = 4
	if err := m.flushDPAProcessEvents(); err != nil || eq.producer != 5 || second.producer != 1 || len(m.dpaProcessEvents) != 0 {
		t.Fatal("retry", err)
	}
	m.queueDPAProcessEvent(m.dpaProcessIDs[pid])
	replacement := *eq
	replacement.producer = 0
	m.eqs[eqID] = &replacement
	delete(m.eqs, eqID+1)
	if err := m.flushDPAProcessEvents(); err != nil || replacement.producer != 0 || len(m.dpaProcessEvents) != 0 {
		t.Fatal("recycled EQ", err)
	}
}

func TestDPAEventCapabilityMailbox(t *testing.T) {
	m, _ := newTestModel(t)
	m.enabled = true
	m.pccReactionPoint = true
	in := make([]byte, 16)
	binary.BigEndian.PutUint16(in[6:], 0x29)
	out := ownerStatus(t, m, 0x100, in, 4112, 0)
	if binary.BigEndian.Uint64(out[16:]) != 1<<0x27 || binary.BigEndian.Uint64(out[48:]) != 1<<9 {
		t.Fatal("event capabilities")
	}
	caps := m.maximumCaps()
	if get(caps[:], "cmd_hca_cap", "event_cap") != 1 || caps[72]&0x3f != 0x34 {
		t.Fatal("event/copy capability gate")
	}
	m.pccReactionPoint = false
	ownerStatus(t, m, 0x100, in, 4112, 2)
}
