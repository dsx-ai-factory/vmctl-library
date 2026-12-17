// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestKernelHWSHandoffToUserFDB(t *testing.T) {
	m, mem, link, sq, rtc, root := gtaFixture(t)
	uid := steeringUID(t, m)
	target, group := ownedTable(t, m, uid, 4, 1)
	rule := managedRule(target, group, 0, 4, 0, 0, 4, 0, uplinkVport)
	binary.BigEndian.PutUint16(rule[2:], uid)
	mustCommand(t, m, 0x936, rule)
	sid := binary.BigEndian.Uint32(m.hwsLeaves[resourceKey{hwsRTC, rtc}].context[32:])
	jump := stcModify(0, sid, 1, 0x82, 3, target)
	mustCommand(t, m, 0xa01, jump)
	destroy := steeringRequest(uid, 64)
	destroy[16] = 4
	binary.BigEndian.PutUint32(destroy[20:], target)
	assertDestroyReference(t, m, 0x931, destroy)
	frame := ethernetFrame()
	postGTA(t, m, mem, sq, gtaWQE(sq, rtc, 0, false, frame))
	gtaRoot(t, m, root)
	m.forwardManaged(hostVport, 0, frame)
	if len(link.tx) != 1 || !bytes.Equal(link.tx[0], frame) {
		t.Fatal("kernel HWS handoff did not forward real packet")
	}
	// A published terminal STC can change to DROP; the user table still
	// has its own live entry/group until explicitly removed.
	mustCommand(t, m, 0xa01, stcModify(0, sid, 1, 0x83, 3, 0))
	assertDestroyReference(t, m, 0x931, destroy)
	binary.BigEndian.PutUint32(mem.data[0x30000:], m.cqs[1].producer)
	postGTA(t, m, mem, sq, gtaWQE(sq, rtc, 2, true, frame))
	m.forwardManaged(hostVport, 0, frame)
	if len(link.tx) != 1 {
		t.Fatal("deleted handoff still forwards")
	}
	assertDestroyReference(t, m, 0x931, destroy)
	mustCommand(t, m, 0xa01, stcModify(0, sid, 1, 0x83, 3, 0))
	// Remove the user's own entry/group before releasing its table.
	del := steeringRequest(uid, 64)
	del[16] = 4
	binary.BigEndian.PutUint32(del[20:], target)
	mustCommand(t, m, 0x938, del)
	binary.BigEndian.PutUint32(del[24:], group)
	mustCommand(t, m, 0x934, del)
	mustCommand(t, m, 0x931, destroy)
	ownerStatus(t, m, 0xa01, jump, 16, 3)
}

func handoffUserQueue(t *testing.T, m *Model) (uint16, uint32, uint32, uint32, []byte) {
	t.Helper()
	eq := byte(1) // The kernel fixture already created this event queue.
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
	return uid, uar, cqn, sqn, in
}

func TestKernelHWSHandoffToUserRTC(t *testing.T) {
	m, mem, link, ksq, krtc, root := gtaFixture(t)
	uid, uar, cq, sq, _ := handoffUserQueue(t, m)
	ri := rtcRequest(t, m, uid, 0xb)
	binary.BigEndian.PutUint32(ri[32:], get32(m.objects[resourceKey{0x904, sq}].context[48:], "wq", "pd"))
	si := hwsRequest(uid, hwsSTC, 0, 144)
	si[12], si[33] = 3, 0xb
	sid := mustCommand(t, m, 0xa00, si)
	binary.BigEndian.PutUint32(ri[48:], sid)
	for i, pos := range []byte{0, 3, 5, 6, 7} {
		action := byte(0)
		if i == 1 {
			action = 0x86
		}
		mustCommand(t, m, 0xa01, stcModify(uid, sid, uint32(i), action, pos, 0))
	}
	rtc := mustCommand(t, m, 0xa00, ri)
	target := graphTable(t, m, uid, 1, true)
	mustCommand(t, m, 0x93c, rtcBind(uid, target, 0, rtc))
	frame := ethernetFrame()
	userPostGTA(t, m, mem, uar, sq, gtaWQE(sq, rtc, 0, false, frame))
	if m.cqs[cq].producer != 1 || mem.data[0x4003f]&0xf0 != 0 {
		t.Fatal("user RTC programming failed")
	}
	ksid := binary.BigEndian.Uint32(m.hwsLeaves[resourceKey{hwsRTC, krtc}].context[32:])
	mustCommand(t, m, 0xa01, stcModify(0, ksid, 1, 0x82, 3, target))
	postGTA(t, m, mem, ksq, gtaWQE(ksq, krtc, 0, false, frame))
	gtaRoot(t, m, root)
	m.forwardManaged(hostVport, 0, frame)
	if len(link.tx) != 1 || !bytes.Equal(link.tx[0], frame) {
		t.Fatal("kernel RTC to user RTC did not forward")
	}
	assertIncomingReference(t, m, resourceKey{0x930, target})
	// User queue deletion revokes packet forwarding without changing kernel rules.
	binary.BigEndian.PutUint32(mem.data[0x30000:], m.cqs[cq].producer)
	userPostGTA(t, m, mem, uar, sq, gtaWQE(sq, rtc, 2, true, frame))
	m.forwardManaged(hostVport, 0, frame)
	if len(link.tx) != 1 {
		t.Fatal("removed user rule still forwarded")
	}
	m.resetResources()
	if len(m.tables) != 0 || len(m.hwsLeaves) != 0 {
		t.Fatal("handoff resources survived reset")
	}
}
