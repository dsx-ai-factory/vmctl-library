//go:build connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// This fixture configures the native CX9 manager; no BF3 model or SF manager
// is substituted. All resource programming uses the public firmware mailbox.
func cx9HWSManager(t *testing.T) (*Model, *memory) {
	m, mem := newTestModel(t)
	m.ConfigureFunction(true, true, 9, nil)
	m.ConfigureESwitchManager(true)
	m.remoteAdmin = 2
	m.enabled, m.initialized = true, true
	m.setHostGate(true)
	return m, mem
}
func steeringRequest(uid uint16, size int) []byte {
	in := make([]byte, size)
	binary.BigEndian.PutUint16(in[2:], uid)
	return in
}
func steeringUID(t *testing.T, m *Model) uint16 {
	t.Helper()
	return uint16(mustCommand(t, m, 0xa04, make([]byte, 64)))
}
func ownerStatus(t *testing.T, m *Model, op uint16, in []byte, outSize int, want byte) []byte {
	t.Helper()
	out := firmware(t, m, op, in, outSize)
	if out[0] != want {
		t.Fatalf("op%x status%x want%x", op, out[0], want)
	}
	return out
}
func hwsRequest(uid, kind uint16, id uint32, size int) []byte {
	in := steeringRequest(uid, size)
	binary.BigEndian.PutUint16(in[6:], kind)
	binary.BigEndian.PutUint32(in[8:], id)
	return in
}
func TestHWSLeafLifecycle(t *testing.T) {
	m, _ := cx9HWSManager(t)
	uid := steeringUID(t, m)
	other := steeringUID(t, m)
	for _, kind := range []uint16{0x18, 0x42} {
		in := hwsRequest(uid, kind, 0, 144)
		if kind == 0x42 {
			in[12], in[33] = 2, 0xa
		} else {
			in[35] = 61
			in[48], in[59], in[64], in[100], in[143] = 4, 6, 8, 0xff, 0x55
		}
		id := mustCommand(t, m, 0xa00, in)
		query := hwsRequest(uid, kind, id, 16)
		out := ownerStatus(t, m, 0xa02, query, 144, 0)
		if !bytes.Equal(out[16:], in[16:]) {
			t.Fatal("descriptor did not round trip")
		}
		foreign := hwsRequest(other, kind, id, 16)
		ownerStatus(t, m, 0xa02, foreign, 144, 3)
		ownerStatus(t, m, 0xa03, foreign, 16, 3)
		destroyUID := make([]byte, 16)
		binary.BigEndian.PutUint16(destroyUID[10:], uid)
		ownerStatus(t, m, 0xa06, destroyUID, 16, 6)
		if kind == 0x42 {
			binary.BigEndian.PutUint32(query[12:], 3)
			ownerStatus(t, m, 0xa02, query, 144, 0)
			ownerStatus(t, m, 0xa03, query, 16, 3)
			binary.BigEndian.PutUint32(query[12:], 4)
			ownerStatus(t, m, 0xa02, query, 144, 3)
			clear(query[12:])
		}
		modify := hwsRequest(uid, kind, id, 144)
		ownerStatus(t, m, 0xa01, modify, 16, 2)
		ownerStatus(t, m, 0xa03, query, 16, 0)
		ownerStatus(t, m, 0xa03, query, 16, 5)
	}
	destroyUID := make([]byte, 16)
	binary.BigEndian.PutUint16(destroyUID[10:], uid)
	ownerStatus(t, m, 0xa06, destroyUID, 16, 0)
}
func TestHWSLeafValidationIsAtomic(t *testing.T) {
	for _, kind := range []uint16{0x18, 0x42} {
		m, _ := cx9HWSManager(t)
		uid := steeringUID(t, m)
		valid := hwsRequest(uid, kind, 0, 144)
		reserved := []int{4, 5, 8, 13, 14, 15, 16, 23, 24, 32, 36, 56, 58, 60, 63, 72, 99}
		if kind == 0x42 {
			valid[33] = 0xb
			reserved = append(reserved, 34, 143)
		} else {
			valid[35] = 61
			reserved = append(reserved, 33, 34)
		}
		for _, at := range reserved {
			in := bytes.Clone(valid)
			in[at] = 1
			ownerStatus(t, m, 0xa00, in, 16, 3)
			if len(m.hwsLeaves) != 0 {
				t.Fatalf("kind%x byte%d allocated on failure", kind, at)
			}
		}
		for _, log := range []byte{17, 31, 0x80, 0xff} {
			in := bytes.Clone(valid)
			in[12] = log
			ownerStatus(t, m, 0xa00, in, 16, 3)
		}
		in := bytes.Clone(valid)
		if kind == 0x42 {
			in[33] = 4
		} else {
			in[35] = 0
		}
		ownerStatus(t, m, 0xa00, in, 16, 3)
		if kind == 0x18 {
			in = bytes.Clone(valid)
			in[12] = 1
			ownerStatus(t, m, 0xa00, in, 16, 3)
		}
		ownerStatus(t, m, 0xa00, valid[:64], 16, 3)
		ownerStatus(t, m, 0xa00, valid, 12, 0x51)
		id := mustCommand(t, m, 0xa00, valid)
		query := hwsRequest(uid, kind, id, 16)
		ownerStatus(t, m, 0xa02, query, 16, 0x51)
		binary.BigEndian.PutUint32(query[12:], 0x80000000)
		ownerStatus(t, m, 0xa02, query, 144, 3)
		clear(query[12:])
		ownerStatus(t, m, 0xa03, append(query, 0), 16, 3)
		out := ownerStatus(t, m, 0xa02, query, 144, 0)
		if !bytes.Equal(out[16:], valid[16:]) {
			t.Fatal("failed command mutated descriptor")
		}
		ownerStatus(t, m, 0x103, make([]byte, 16), 16, 6)
		m.resetResources()
		if len(m.hwsLeaves) != 0 {
			t.Fatal("reset leaked leaf resources")
		}
	}
}
func rtcRequest(t *testing.T, m *Model, uid uint16, direction byte) []byte {
	t.Helper()
	pd := mustCommand(t, m, 0x800, steeringRequest(uid, 16))
	def := hwsRequest(uid, 0x18, 0, 144)
	def[35] = 61
	defID := mustCommand(t, m, 0xa00, def)
	ste := hwsRequest(uid, 0x42, 0, 144)
	ste[12], ste[33] = 2, direction
	steID := mustCommand(t, m, 0xa00, ste)
	stc := hwsRequest(uid, 0x40, 0, 144)
	stc[33] = direction
	stcID := mustCommand(t, m, 0xa00, stc)
	in := hwsRequest(uid, 0x41, 0, 144)
	binary.BigEndian.PutUint32(in[32:], pd)
	in[39], in[40], in[41] = 2, 4, direction
	binary.BigEndian.PutUint32(in[44:], defID)
	binary.BigEndian.PutUint32(in[48:], stcID)
	binary.BigEndian.PutUint32(in[52:], steID)
	return in
}
func rtcBind(uid uint16, table, rx, tx uint32) []byte {
	in := steeringRequest(uid, 64)
	in[15], in[16] = 2, 4
	binary.BigEndian.PutUint32(in[20:], table)
	binary.BigEndian.PutUint32(in[48:], rx)
	binary.BigEndian.PutUint32(in[52:], tx)
	return in
}
func stcModify(uid uint16, id, offset uint32, action, position byte, target uint32) []byte {
	in := hwsRequest(uid, 0x40, id, 144)
	binary.BigEndian.PutUint32(in[12:], offset)
	in[23], in[34], in[35] = 1, position, action
	binary.BigEndian.PutUint32(in[48:], target)
	return in
}
func graphTable(t *testing.T, m *Model, uid uint16, level byte, rtc bool) uint32 {
	t.Helper()
	in := steeringRequest(uid, 64)
	in[16], in[25] = 4, level
	if rtc {
		in[26] = 0x80
	}
	return mustCommand(t, m, 0x930, in)
}

// Existing forwarding tests inspect a live reference without issuing a destroy:
// an accepted userspace destroy now retires the object and ends its use.
func assertDestroyReference(t *testing.T, m *Model, op uint16, in []byte) {
	t.Helper()
	uid := binary.BigEndian.Uint16(in[2:4])
	key := resourceKey{binary.BigEndian.Uint16(in[6:8]), binary.BigEndian.Uint32(in[8:12])}
	eligible := op == 0xa03 && key.kind != hwsARG && key.kind != hwsPattern && hwsLeafType(key.kind)
	if op == 0x931 {
		key = resourceKey{0x930, binary.BigEndian.Uint32(in[20:24])}
		table := m.tables[key.id]
		eligible = table != nil && table.rtc
	}
	if uid == 0 || uid == sharedSteeringUID || !eligible {
		ownerStatus(t, m, op, in, 16, 6)
		return
	}
	life := m.resourceLife[key]
	if life == nil || life.incoming == 0 {
		t.Fatalf("resource %#v has no recorded incoming reference", key)
	}
}
func ringOwnedSQ(t *testing.T, m *Model, uar, sqn uint32) {
	t.Helper()
	var db [8]byte
	binary.BigEndian.PutUint32(db[4:], sqn<<8|1)
	if err := m.Write(uint64(uar)<<12|0x800, binary.LittleEndian.Uint64(db[:]), 8); err != nil {
		t.Fatal(err)
	}
	if err := m.HandleEvents(); err != nil {
		t.Fatal(err)
	}
}
func queueUMEM(t *testing.T, m *Model, uid uint16, page uint64) uint32 {
	t.Helper()
	in := steeringRequest(uid, 56)
	binary.BigEndian.PutUint64(in[40:], 1)
	binary.BigEndian.PutUint64(in[48:], page)
	return mustCommand(t, m, 0xa08, in)
}
func devxQueueFixture(t *testing.T) (*Model, *memory, uint16, uint32, uint32, uint32, []byte) {
	t.Helper()
	m, mem := cx9HWSManager(t)
	eq := createTestEQ(t, m)
	uid := steeringUID(t, m)
	uar := mustCommand(t, m, 0x802, steeringRequest(uid, 16))
	pd := mustCommand(t, m, 0x800, steeringRequest(uid, 16))
	cq := steeringRequest(uid, 280)
	for k, v := range map[string]uint64{"log_cq_size": 2, "uar_page": uint64(uar), "c_eqn_or_apu_element": uint64(eq), "dbr_addr": 0x30000} {
		set(cq[16:80], "cqc", k, v)
	}
	binary.BigEndian.PutUint64(cq[272:], 0x40000)
	cqn := mustCommand(t, m, 0x400, cq)
	ring := queueUMEM(t, m, uid, 0x50001)
	db := queueUMEM(t, m, uid, 0x31001)
	in := steeringRequest(uid, 272)
	in[32], in[33] = 0x10, 1
	set(in[32:], "sqc", "cqn", uint64(cqn))
	wq := in[80:]
	for k, v := range map[string]uint64{"pd": uint64(pd), "uar_page": uint64(uar), "wq_type": 1, "log_wq_stride": 6, "log_wq_sz": 2} {
		set(wq, "wq", k, v)
	}
	wq[36] = 0xc0
	binary.BigEndian.PutUint32(wq[40:], db)
	binary.BigEndian.PutUint32(wq[44:], ring)
	sqn := mustCommand(t, m, 0x904, in)
	state := steeringRequest(uid, 272)
	binary.BigEndian.PutUint32(state[8:], sqn)
	set(state[32:], "sqc", "state", 1)
	mustCommand(t, m, 0x905, state)
	return m, mem, uid, uar, cqn, sqn, in
}
func TestDevXNonWireQueueNOPAndErrorRecovery(t *testing.T) {
	m, mem, uid, uar, cqn, sqn, _ := devxQueueFixture(t)
	post := func(op byte) {
		clear(mem.data[0x50000:0x50040])
		mem.data[0x50003] = op
		binary.BigEndian.PutUint32(mem.data[0x50004:], sqn<<8|1)
		mem.data[0x5000b] = 8
		binary.BigEndian.PutUint32(mem.data[0x31004:], 1)
		ringOwnedSQ(t, m, uar, sqn)
	}
	post(0)
	if m.cqs[cqn].producer != 1 || mem.data[0x4003f] != 0 {
		t.Fatal("NOP did not produce real CQE")
	}
	state := steeringRequest(uid, 272)
	state[8] = 0x10
	state[11] = byte(sqn)
	mustCommand(t, m, 0x905, state)
	state[8] = 0
	set(state[32:], "sqc", "state", 1)
	mustCommand(t, m, 0x905, state)
	post(0x2c)
	if mem.data[0x4007f] != 0xd0 || get(m.objects[resourceKey{0x904, sqn}].context, "sqc", "state") != 3 {
		t.Fatal("unsupported steering WQE did not error")
	}
	state[8] = 0x30
	set(state[32:], "sqc", "state", 0)
	mustCommand(t, m, 0x905, state)
	state[8] = 0
	set(state[32:], "sqc", "state", 1)
	mustCommand(t, m, 0x905, state)
	post(0)
	if m.cqs[cqn].producer != 3 || mem.data[0x400bf] != 0 {
		t.Fatal("queue failed to recover")
	}
}
func gtaFixture(t *testing.T) (*Model, *memory, *testLink, uint32, uint32, uint32) {
	t.Helper()
	m, mem := cx9HWSManager(t)
	return gtaFixtureModel(t, m, mem)
}

// gtaFixtureModel programs the same mailbox/GTA fixture on an already configured
// manager, allowing topology tests to select its plane before driver startup.
func gtaFixtureModel(t *testing.T, m *Model, mem *memory) (*Model, *memory, *testLink, uint32, uint32, uint32) {
	t.Helper()
	eq := createTestEQ(t, m)
	rtc := rtcRequest(t, m, 0, 0xb)
	def := hwsRequest(0, hwsDefiner, 0, 144)
	def[35] = 61
	def[50] = 1 // DW1 selects header DW1.
	for _, at := range []int{128, 129, 132, 133, 134, 135} {
		def[at] = 0xff
	} // context mask offsets28,29,32..35.
	defID := mustCommand(t, m, 0xa00, def)
	binary.BigEndian.PutUint32(rtc[44:], defID)
	stc := hwsRequest(0, hwsSTC, 0, 144)
	stc[12], stc[33] = 3, 0xb
	stcID := mustCommand(t, m, 0xa00, stc)
	binary.BigEndian.PutUint32(rtc[48:], stcID)
	for i, pos := range []byte{0, 3, 5, 6, 7} {
		action := byte(0)
		if i == 1 {
			action = 0x86
		}
		mustCommand(t, m, 0xa01, stcModify(0, stcID, uint32(i), action, pos, 0))
	}
	rtcID := mustCommand(t, m, 0xa00, rtc)
	cq := make([]byte, 280)
	for k, v := range map[string]uint64{"log_cq_size": 2, "uar_page": 2, "c_eqn_or_apu_element": uint64(eq), "dbr_addr": 0x30000} {
		set(cq[16:80], "cqc", k, v)
	}
	binary.BigEndian.PutUint64(cq[272:], 0x40000)
	cqn := mustCommand(t, m, 0x400, cq)
	sq := make([]byte, 280)
	sq[32], sq[33] = 0x10, 1
	set(sq[32:], "sqc", "cqn", uint64(cqn))
	for k, v := range map[string]uint64{"pd": uint64(binary.BigEndian.Uint32(rtc[32:36])), "uar_page": 2, "wq_type": 1, "log_wq_stride": 6, "log_wq_sz": 2, "dbr_addr": 0x31000} {
		set(sq[80:], "wq", k, v)
	}
	binary.BigEndian.PutUint64(sq[272:], 0x50000)
	sqn := mustCommand(t, m, 0x904, sq)
	ready := make([]byte, 272)
	binary.BigEndian.PutUint32(ready[8:], sqn)
	set(ready[32:], "sqc", "state", 1)
	mustCommand(t, m, 0x905, ready)
	table := graphTable(t, m, 0, 0, true)
	mustCommand(t, m, 0x93c, rtcBind(0, table, 0, rtcID))
	link := &testLink{}
	m.SetManagedLinks(&testLink{}, link)
	return m, mem, link, sqn, rtcID, table
}
func gtaWQE(sqn, rtc uint32, index uint16, remove bool, frame []byte) []byte {
	w := make([]byte, 128)
	w[3] = 0x2c
	binary.BigEndian.PutUint16(w[1:], index)
	binary.BigEndian.PutUint32(w[4:], sqn<<8|8)
	w[11] = 8
	binary.BigEndian.PutUint32(w[12:], rtc)
	if remove {
		w[16] = 0x10
	} else {
		binary.BigEndian.PutUint32(w[20:], 4<<29)
		for i := 1; i < 5; i++ {
			binary.BigEndian.PutUint32(w[20+i*4:], uint32(i))
		}
	}
	copy(w[112:114], frame[4:6])
	copy(w[116:120], frame[:4])
	return w
}
func postGTA(t *testing.T, m *Model, mem *memory, sqn uint32, w []byte) {
	t.Helper()
	index := binary.BigEndian.Uint16(w[1:3])
	for i, b := range w {
		mem.data[0x50000+(int(index)*64+i)%256] = b
	}
	binary.BigEndian.PutUint32(mem.data[0x31004:], uint32(index+2))
	ringOwnedSQ(t, m, 2, sqn)
}
func gtaRoot(t *testing.T, m *Model, table uint32) {
	t.Helper()
	in := steeringRequest(0, 64)
	in[16] = 4
	binary.BigEndian.PutUint32(in[20:], table)
	mustCommand(t, m, 0x92f, in)
}
func resetGTAQueue(t *testing.T, m *Model, sqn uint32) {
	t.Helper()
	sq := m.objects[resourceKey{0x904, sqn}]
	in := steeringRequest(sq.owner, 272)
	binary.BigEndian.PutUint32(in[8:], sqn)
	in[8] |= byte(get(sq.context, "sqc", "state")) << 4
	mustCommand(t, m, 0x905, in)
	in[8] = 0
	set(in[32:], "sqc", "state", 1)
	mustCommand(t, m, 0x905, in)
}
func TestHWSSteeringWQEChangesRealPacketForwarding(t *testing.T) {
	m, mem, link, sqn, rtc, table := gtaFixture(t)
	frame := ethernetFrame()
	postGTA(t, m, mem, sqn, gtaWQE(sqn, rtc, 0, false, frame))
	if mem.data[0x4003f] != 0 || binary.BigEndian.Uint32(mem.data[0x40038:])>>24 != 0x2c {
		t.Fatal("GTA activation CQE failed")
	}
	root := make([]byte, 64)
	root[16] = 4
	binary.BigEndian.PutUint32(root[20:], table)
	mustCommand(t, m, 0x92f, root)
	if _, err := m.forwardHWSForTest(hostVport, frame); err != nil {
		t.Fatal(err)
	}
	if len(link.tx) != 1 || !bytes.Equal(link.tx[0], frame) {
		t.Fatal("activated rule did not forward unchanged frame")
	}
	miss := append([]byte(nil), frame...)
	miss[0] ^= 1
	if _, err := m.forwardHWSForTest(hostVport, miss); err != nil {
		t.Fatal(err)
	}
	if len(link.tx) != 1 {
		t.Fatal("MAC miss forwarded")
	}
	postGTA(t, m, mem, sqn, gtaWQE(sqn, rtc, 2, true, frame))
	if mem.data[0x4007f] != 0 {
		t.Fatal("GTA deletion failed")
	}
	if _, err := m.forwardHWSForTest(hostVport, frame); err != nil {
		t.Fatal(err)
	}
	if len(link.tx) != 1 {
		t.Fatal("deleted rule forwarded")
	}
}
func TestHWSSteeringMalformedActivationIsAtomic(t *testing.T) {
	for _, at := range []int{0, 2, 4, 7, 8, 11, 12, 16, 19, 20, 24, 28, 32, 36, 40, 63, 64, 95} {
		t.Run(string(rune('a'+at)), func(t *testing.T) {
			m, mem, _, sqn, rtc, _ := gtaFixture(t)
			w := gtaWQE(sqn, rtc, 0, false, ethernetFrame())
			w[at] ^= 0x80
			copy(mem.data[0x50000:], w)
			binary.BigEndian.PutUint32(mem.data[0x31004:], 2)
			ringOwnedSQ(t, m, 2, sqn)
			if mem.data[0x4003f] != 0xd0 || len(m.hwsLeaves[resourceKey{hwsRTC, rtc}].entries) != 0 {
				t.Fatal("malformed activation changed rules or succeeded")
			}
			resetGTAQueue(t, m, sqn)
			postGTA(t, m, mem, sqn, gtaWQE(sqn, rtc, 0, false, ethernetFrame()))
			if mem.data[0x4007f] != 0 || len(m.hwsLeaves[resourceKey{hwsRTC, rtc}].entries) != 1 {
				t.Fatal("valid request did not recover")
			}
		})
	}
}
func TestHWSSteeringCompletionFailureIsAtomic(t *testing.T) {
	m, mem, _, sqn, rtc, _ := gtaFixture(t)
	w := gtaWQE(sqn, rtc, 0, false, ethernetFrame())
	copy(mem.data[0x50000:], w)
	binary.BigEndian.PutUint32(mem.data[0x31004:], 2)
	mem.failWrite = 0x4003f
	var db [8]byte
	binary.BigEndian.PutUint32(db[4:], sqn<<8|1)
	if err := m.Write(2<<12|0x800, binary.LittleEndian.Uint64(db[:]), 8); err != nil {
		t.Fatal(err)
	}
	if err := m.HandleEvents(); err == nil {
		t.Fatal("hidden CQ DMA failure")
	}
	sq := m.objects[resourceKey{0x904, sqn}]
	if sq.consumer != 0 || len(m.hwsLeaves[resourceKey{hwsRTC, rtc}].entries) != 0 {
		t.Fatal("unpublished completion committed activation")
	}
	mem.failWrite = ^uint64(0)
	resetGTAQueue(t, m, sqn)
	ringOwnedSQ(t, m, 2, sqn)
	if sq.consumer != 2 || len(m.hwsLeaves[resourceKey{hwsRTC, rtc}].entries) != 1 {
		t.Fatal("failed completion could not retry")
	}
}
func TestHWSSteeringDropReplacementAndLifetime(t *testing.T) {
	m, mem, link, sqn, rtc, table := gtaFixture(t)
	leaf := m.hwsLeaves[resourceKey{hwsRTC, rtc}]
	stc := binary.BigEndian.Uint32(leaf.context[32:36])
	mustCommand(t, m, 0xa01, stcModify(0, stc, 5, 0x83, 3, 0))
	frame := ethernetFrame()
	gtaRoot(t, m, table)
	postGTA(t, m, mem, sqn, gtaWQE(sqn, rtc, 0, false, frame))
	mustCommand(t, m, 0xa01, stcModify(0, stc, 1, 0x83, 3, 0))
	drop := gtaWQE(sqn, rtc, 2, false, frame)
	binary.BigEndian.PutUint32(drop[24:], 5)
	postGTA(t, m, mem, sqn, drop)
	if len(leaf.entries) != 1 {
		t.Fatal("replacement leaked a slot")
	}
	if _, err := m.forwardHWSForTest(hostVport, frame); err != nil {
		t.Fatal(err)
	}
	if len(link.tx) != 0 {
		t.Fatal("DROP forwarded")
	}
	// Replaced slots release their action references; a live terminal STC
	// can be reused without deleting the rule or its RTC.
	mustCommand(t, m, 0xa01, stcModify(0, stc, 1, 0x83, 3, 0))
	mustCommand(t, m, 0xa01, stcModify(0, stc, 5, 0x86, 3, 0))
	assertDestroyReference(t, m, 0xa03, hwsRequest(0, hwsRTC, rtc, 16))
	mustCommand(t, m, 0x93c, rtcBind(0, table, 0, 0))
	postGTA(t, m, mem, sqn, gtaWQE(sqn, rtc, 4, true, frame))
	mustCommand(t, m, 0xa01, stcModify(0, stc, 5, 0x86, 3, 0))
	ownerStatus(t, m, 0xa03, hwsRequest(0, hwsRTC, rtc, 16), 16, 0)
	// A stale RTC must produce an error without resurrecting storage.
	postGTA(t, m, mem, sqn, gtaWQE(sqn, rtc, 6, false, frame))
	if mem.data[0x400ff] != 0xd0 {
		t.Fatal("stale RTC accepted")
	}
}
func TestHWSSteeringCQBackpressureAndSharedCapacity(t *testing.T) {
	m, mem, _, sqn, rtc, _ := gtaFixture(t)
	leaf := m.hwsLeaves[resourceKey{hwsRTC, rtc}]
	other := hwsRequest(0, hwsRTC, 0, 144)
	copy(other[16:], leaf.context[:])
	otherID := mustCommand(t, m, 0xa00, other)
	for i := 0; i < 4; i++ {
		f := ethernetFrame()
		f[0] = byte(i)
		postGTA(t, m, mem, sqn, gtaWQE(sqn, rtc, uint16(2*i), false, f))
	}
	if len(leaf.entries) != 4 {
		t.Fatal("STE range did not fill")
	}
	f := ethernetFrame()
	f[0] = 9
	postGTA(t, m, mem, sqn, gtaWQE(sqn, otherID, 8, false, f))
	if m.objects[resourceKey{0x904, sqn}].consumer != 8 {
		t.Fatal("full CQ consumed WQE")
	}
	binary.BigEndian.PutUint32(mem.data[0x30000:], 4)
	ringOwnedSQ(t, m, 2, sqn)
	if mem.data[0x4003f] != 0xd1 || len(m.hwsLeaves[resourceKey{hwsRTC, otherID}].entries) != 0 {
		t.Fatal("overlapping RTC overcommitted shared STE storage")
	}
	resetGTAQueue(t, m, sqn)
	f[0] = 0
	postGTA(t, m, mem, sqn, gtaWQE(sqn, rtc, 0, true, f))
	f[0] = 9
	postGTA(t, m, mem, sqn, gtaWQE(sqn, otherID, 2, false, f))
	if len(m.hwsLeaves[resourceKey{hwsRTC, otherID}].entries) != 1 {
		t.Fatal("deletion did not release shared capacity")
	}
	m.resetResources()
	if len(m.hwsLeaves) != 0 || len(m.objects) != 0 {
		t.Fatal("reset retained steering state")
	}
}
func (m *Model) forwardHWSForTest(source uint16, frame []byte) (bool, error) {
	m.forwardManaged(source, 0, frame)
	return true, nil
}

func userPostGTA(t *testing.T, m *Model, mem *memory, uar, sqn uint32, w []byte) {
	t.Helper()
	index := binary.BigEndian.Uint16(w[1:3])
	for i, b := range w {
		mem.data[0x50000+(int(index)*64+i)%256] = b
	}
	binary.BigEndian.PutUint32(mem.data[0x31004:], uint32(index+2))
	ringOwnedSQ(t, m, uar, sqn)
}
