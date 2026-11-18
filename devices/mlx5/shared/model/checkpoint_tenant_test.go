// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package model

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// Tenant SFs retain their guest-programmed receive queues and manager FDB rule.
// Resume must not require a controller replay, and only destination DMA may run.
func TestCheckpointTenantSFReceiveAndRuleDeletion(t *testing.T) {
	m, mem := newTestModel(t)
	m.ConfigureFunction(true, true, 0x0200000012345678, nil)
	m.ConfigureESwitchManager(true)
	if !m.connectX9 {
		if err := m.ConfigureSFGeometry(45, 14); err != nil {
			t.Fatal(err)
		}
	}
	if err := m.DeclareSFs(); err != nil {
		t.Fatal(err)
	}
	m.enabled, m.initialized = true, true
	const port = uint16(SFBaseID + 3)
	mustCommand(t, m, opAllocSF, sfRequest(port, 16))
	mustCommand(t, m, opEnableHCA, sfRequest(port, 16))
	sf := m.sfFor(port).model
	mustCommand(t, sf, opEnableHCA, make([]byte, 16))
	sf.initialized = true
	packetFixtureModel(t, sf, mem)
	sf.port.admin, sf.port.vportAdmin = 1, 2
	m.port.admin, m.port.uplinkAdmin = 1, 2
	m.RebindManagedLinks(&testLink{}, &testLink{})
	td := mustCommand(t, sf, 0x816, make([]byte, 16))
	in := make([]byte, 272)
	set(in[32:], "tirc", "transport_domain", uint64(td))
	set(in[32:], "tirc", "inline_rqn", 1)
	tir := mustCommand(t, sf, 0x900, in)
	nic, nicGroup := managedTable(t, sf, 0, false, false)
	mustCommand(t, sf, 0x936, managedRule(nic, nicGroup, 0, 0, 0, 0, 4, 2, tir))
	table, group := managedTable(t, m, 4, true, false)
	mustCommand(t, m, 0x936, managedRule(table, group, 0, 4, uplinkVport, 0, 4, 0, uint32(port)))
	wqe := mem.data[0x51000:0x51010]
	binary.BigEndian.PutUint32(wqe, 16384)
	binary.BigEndian.PutUint32(wqe[4:], 0x144)
	binary.BigEndian.PutUint64(wqe[8:], 0x61000)
	binary.BigEndian.PutUint32(mem.data[0x30018:], 1)
	if err := m.Freeze(t.Context()); err != nil {
		t.Fatal(err)
	}
	data, err := m.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	sourceRAM := bytes.Clone(mem.data)
	freshMem := &memory{data: bytes.Clone(mem.data), failRead: ^uint64(0), failWrite: ^uint64(0)}
	restored := checkpointTarget(t, m, freshMem)
	restored.RebindManagedLinks(&testLink{}, &testLink{})
	if err := restored.Deserialize(data); err != nil {
		t.Fatal(err)
	}
	if err := restored.Resume(t.Context()); err != nil {
		t.Fatal(err)
	}
	child := restored.sfFor(port).model
	if child.memory != freshMem || child.parent != restored {
		t.Fatal("tenant SF retained source DMA")
	}
	frame := ethernetFrame()
	restored.forwardManaged(uplinkVport, 0, frame)
	if child.cqs[2].producer != 1 || !bytes.Equal(freshMem.data[0x61000:0x61000+len(frame)], frame) {
		t.Fatal("restored tenant rule did not reach SF receive DMA")
	}
	if !bytes.Equal(mem.data, sourceRAM) {
		t.Fatal("destination accessed source guest RAM")
	}
	// Delete the restored rule, then post another receive. A saved reference must
	// not keep forwarding after the tenant is removed.
	del := make([]byte, 64)
	del[16] = 4
	binary.BigEndian.PutUint32(del[20:], table)
	mustCommand(t, restored, 0x938, del)
	copy(freshMem.data[0x51010:0x51020], wqe)
	binary.BigEndian.PutUint64(freshMem.data[0x51018:], 0x62000)
	binary.BigEndian.PutUint32(freshMem.data[0x30018:], 2)
	restored.forwardManaged(uplinkVport, 0, frame)
	if child.cqs[2].producer != 1 {
		t.Fatal("deleted restored tenant rule still forwards")
	}
	// A new tenant can be created after restore without replacing the saved SF.
	next := uint16(SFBaseID + 4)
	mustCommand(t, restored, opAllocSF, sfRequest(next, 16))
	mustCommand(t, restored, opEnableHCA, sfRequest(next, 16))
	added := restored.sfFor(next).model
	if added == child || added.parent != restored || added.memory != freshMem || restored.sfFor(port).model != child {
		t.Fatal("new tenant replaced the restored SF or used stale DMA")
	}
	if restored.SFGeometry() != m.SFGeometry() {
		t.Fatal("restored SF geometry changed")
	}

}

func TestCheckpointPublishesRestoredSFInitSegments(t *testing.T) {
	source, mem := sfManager(t)
	const index = 3
	mustCommand(t, source, opAllocSF, sfRequest(SFBaseID+index, 16))
	mustCommand(t, source, opEnableHCA, sfRequest(SFBaseID+index, 16))
	source.sfs[index].model.queue = 0x1234567800001000
	data, err := source.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	fresh := checkpointTarget(t, source, mem)
	var segments [MaxSFs]SFInitSegment
	if err := fresh.ObserveSFInitSegments(func(index int, segment SFInitSegment) { segments[index] = segment }); err != nil {
		t.Fatal(err)
	}
	if err := fresh.Deserialize(data); err != nil {
		t.Fatal(err)
	}
	child := fresh.sfs[index].model
	want := SFInitSegment{Revision: uint32(child.Read(4, 4)), CommandHigh: uint32(child.Read(0x10, 4)), CommandLow: uint32(child.Read(0x14, 4)), Initializing: uint32(child.Read(0x1fc, 4))}
	if want == (SFInitSegment{}) || segments[index] != want {
		t.Fatalf("restored SF init memory=%+v, expected %+v", segments[index], want)
	}
}

// The saved tenant tunnel rule must perform decapsulation and receive DMA
// without replaying its GTA programming after restore.
func TestCheckpointTenantVXLANDecapAndReceiveDMA(t *testing.T) {
	m, mem, _, sqn, rtc, stc, _, _ := nicHWSFixture(t)
	in := stcModify(0, stc, 2, 9, 5, 0x58001300)
	in[32] = 2
	mustCommand(t, m, 0xa01, in)
	inner := ethernetFrame()
	outer := make([]byte, 50+len(inner))
	copy(outer[:12], inner[:12])
	binary.BigEndian.PutUint16(outer[12:], 0x0800)
	outer[14], outer[23], outer[42] = 0x45, 17, 8
	binary.BigEndian.PutUint16(outer[16:], uint16(len(outer)-14))
	binary.BigEndian.PutUint16(outer[36:], 4789)
	binary.BigEndian.PutUint16(outer[38:], uint16(len(outer)-34))
	copy(outer[50:], inner)
	postGTA(t, m, mem, sqn, gtaWQE(sqn, rtc, 0, false, outer))
	if err := m.Freeze(t.Context()); err != nil {
		t.Fatal(err)
	}
	data, err := m.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	sourceRAM := bytes.Clone(mem.data)
	freshMem := &memory{data: bytes.Clone(mem.data), failRead: ^uint64(0), failWrite: ^uint64(0)}
	target := checkpointTarget(t, m, freshMem)
	link := &testLink{}
	target.SetPacketLink(link)
	if err := target.Deserialize(data); err != nil {
		t.Fatal(err)
	}
	if err := target.Resume(t.Context()); err != nil {
		t.Fatal(err)
	}
	link.rx = append(link.rx, outer)
	if err := target.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	if freshMem.data[0x4103f] != 0x20 || !bytes.Equal(freshMem.data[0x61000:0x61000+len(inner)], inner) {
		t.Fatal("saved tunnel rule did not decapsulate into restored receive DMA")
	}
	if !bytes.Equal(mem.data, sourceRAM) {
		t.Fatal("tunnel rule accessed source guest RAM")
	}
}
