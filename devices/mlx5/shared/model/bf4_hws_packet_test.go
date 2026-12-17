//go:build !connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"testing"
)

func ownedTable(t *testing.T, m *Model, uid uint16, kind, level byte) (uint32, uint32) {
	t.Helper()
	in := steeringRequest(uid, 64)
	in[16], in[25], in[27] = kind, level, 1
	table := mustCommand(t, m, 0x930, in)
	in = steeringRequest(uid, 1024)
	in[16] = kind
	binary.BigEndian.PutUint32(in[20:], table)
	binary.BigEndian.PutUint32(in[36:], 1)
	group := mustCommand(t, m, 0x933, in)
	return table, group
}
func userEntryFixture(t *testing.T) (*Model, *memory, *testLink, uint16, uint32, uint32, uint32, uint32, uint32, uint32) {
	t.Helper()
	m, mem, uid, uar, _, sqn, _ := devxQueueFixture(t)
	rtc := rtcRequest(t, m, uid, 0xb)
	binary.BigEndian.PutUint32(rtc[32:], get32(m.objects[resourceKey{0x904, sqn}].context[48:], "wq", "pd"))
	stc := hwsRequest(uid, hwsSTC, 0, 144)
	stc[12], stc[33] = 3, 0xb
	stcID := mustCommand(t, m, 0xa00, stc)
	binary.BigEndian.PutUint32(rtc[48:], stcID)
	for i, pos := range []byte{0, 3, 5, 6, 7} {
		action := byte(0)
		if i == 1 {
			action = 0x86
		}
		mustCommand(t, m, 0xa01, stcModify(uid, stcID, uint32(i), action, pos, 0))
	}
	rtcID := mustCommand(t, m, 0xa00, rtc)
	target := graphTable(t, m, uid, 1, true)
	mustCommand(t, m, 0x93c, rtcBind(uid, target, 0, rtcID))
	root, group := managedTable(t, m, 4, false, false)
	link := &testLink{}
	m.SetManagedLinks(&testLink{}, link)
	return m, mem, link, uid, uar, sqn, rtcID, target, root, group
}
func entryJump(uid uint16, table, group, target uint32) []byte {
	in := steeringRequest(uid, 840)
	in[16] = 4
	binary.BigEndian.PutUint32(in[20:], table)
	ctx := in[64:]
	set(ctx, "flow_context", "group_id", uint64(group))
	set(ctx, "flow_context", "action", 4)
	set(ctx, "flow_context", "destination_list_size", 1)
	binary.BigEndian.PutUint32(ctx[768:], 1<<24|target)
	return in
}
func TestHWSKernelFTEAuthorizesUserspacePacketEntry(t *testing.T) {
	m, mem, link, uid, uar, sqn, rtc, target, root, group := userEntryFixture(t)
	frame := ethernetFrame()
	forward := func() {
		t.Helper()
		if _, err := m.forwardHWSForTest(hostVport, frame); err != nil {
			t.Fatal(err)
		}
	}
	userPostGTA(t, m, mem, uar, sqn, gtaWQE(sqn, rtc, 0, false, frame))
	forward()
	if len(link.tx) != 0 {
		t.Fatal("unattached userspace rule received traffic")
	}
	mustCommand(t, m, 0x936, entryJump(0, root, group, target))
	forward()
	if len(link.tx) != 1 || !bytes.Equal(link.tx[0], frame) {
		t.Fatal("authorized userspace RTC did not forward unchanged packet")
	}
	if m.fdbRoot != root || m.tables[root].owner != 0 {
		t.Fatal("attachment replaced kernel root")
	}
	destroy := steeringRequest(uid, 64)
	destroy[16] = 4
	binary.BigEndian.PutUint32(destroy[20:], target)
	assertDestroyReference(t, m, 0x931, destroy)
	userPostGTA(t, m, mem, uar, sqn, gtaWQE(sqn, rtc, 2, true, frame))
	forward()
	if len(link.tx) != 1 {
		t.Fatal("queued rule deletion did not stop forwarding")
	}
	userPostGTA(t, m, mem, uar, sqn, gtaWQE(sqn, rtc, 4, false, frame))
	forward()
	if len(link.tx) != 2 {
		t.Fatal("queue reactivation failed")
	}
	revoke := steeringRequest(0, 64)
	revoke[16] = 4
	binary.BigEndian.PutUint32(revoke[20:], root)
	mustCommand(t, m, 0x938, revoke)
	forward()
	if len(link.tx) != 2 {
		t.Fatal("revoked entry still forwarded")
	}
	ownerStatus(t, m, 0x931, destroy, 16, 0)
	if m.fdbRoot != root {
		t.Fatal("target teardown removed kernel root")
	}
}
func firstPattern(t *testing.T, uid uint16) []byte {
	t.Helper()
	ops, err := hex.DecodeString("30150000005600003016000000530000311d0010005500006000000000000000304a0008005510006000000000000000300600060055180060000000000000003073000200551e0010150000000000001016000000000000")
	if err != nil {
		t.Fatal(err)
	}
	in := hwsRequest(uid, hwsPattern, 0, 560)
	in[32] = 11
	copy(in[48:], ops)
	return in
}
func patternUDP(t *testing.T) []byte {
	t.Helper()
	ip, err := hex.DecodeString("45ab003c1234400040113b9bc0000201c633640204d2162e00280766")
	if err != nil {
		t.Fatal(err)
	}
	frame := append([]byte(nil), ethernetFrame()[:14]...)
	binary.BigEndian.PutUint16(frame[12:], 0x800)
	frame = append(frame, ip...)
	for i := byte(0); i < 32; i++ {
		frame = append(frame, i)
	}
	return frame
}
func TestHWSPatternQueuedPacketAndLifecycle(t *testing.T) {
	t.Run("small", func(t *testing.T) { testHWSPatternQueuedPacketAndLifecycle(t, 2) })
	t.Run("core-pool-boundary", func(t *testing.T) { testHWSPatternQueuedPacketAndLifecycle(t, 20) })
}
func testHWSPatternQueuedPacketAndLifecycle(t *testing.T, log byte) {
	m, mem, link, uid, uar, sq, rtc, target, root, group := userEntryFixture(t)
	pd := get32(m.objects[resourceKey{0x904, sq}].context[48:], "wq", "pd")
	pat := mustCommand(t, m, 0xa00, firstPattern(t, uid))
	arg := mustCommand(t, m, 0xa00, argRequest(uid, pd, log))
	lastOffset := uint32(1)<<log - 1
	sid := binary.BigEndian.Uint32(m.hwsLeaves[resourceKey{hwsRTC, rtc}].context[32:])
	st := stcModify(uid, sid, 5, 0x0e, 6, pat)
	argumentID, argumentOffset := arg, lastOffset-1
	if log == 20 {
		argumentID += argumentOffset
		argumentOffset = 0
	}
	binary.BigEndian.PutUint32(st[52:], argumentID)
	mustCommand(t, m, 0xa01, st)
	assertDestroyReference(t, m, 0xa03, hwsRequest(uid, hwsPattern, pat, 16))
	assertDestroyReference(t, m, 0xa03, hwsRequest(uid, hwsARG, arg, 16))
	frame := patternUDP(t)
	original := bytes.Clone(frame)
	// Use nonzero DW7 to prove 64-byte indexing. Slots 0/1 contain poison.
	userPostGTA(t, m, mem, uar, sq, argWQE(sq, arg, 0, 0xee))
	w := argWQE(sq, arg+lastOffset, 2, 0)
	userPostGTA(t, m, mem, uar, sq, w)
	edit := gtaWQE(sq, rtc, 4, false, frame)
	binary.BigEndian.PutUint32(edit[20:], 3<<29)
	binary.BigEndian.PutUint32(edit[32:], 5)
	clear(edit[36:40])
	binary.BigEndian.PutUint32(edit[92:], argumentOffset)
	userPostGTA(t, m, mem, uar, sq, edit)
	mustCommand(t, m, 0x936, entryJump(0, root, group, target))
	forward := func() {
		t.Helper()
		if _, err := m.forwardHWSForTest(hostVport, frame); err != nil {
			t.Fatal(err)
		}
	}
	forward()
	if len(link.tx) != 1 {
		t.Fatalf("queued pattern not executed: packets=%d", len(link.tx))
	}
	expected := bytes.Clone(frame)
	clear(expected[26:34])
	binary.BigEndian.PutUint16(expected[24:], 0x27d3)
	binary.BigEndian.PutUint16(expected[40:], 0xf39d)
	if !bytes.Equal(link.tx[0], expected) || !bytes.Equal(frame, original) {
		t.Fatalf("pattern bytes\ngot %x\nwant%x", link.tx[0], expected)
	}
	// Runtime consumes new ARG data without rewriting the STE; COPY controls
	// remain immutable even when argument slot control halves contain poison.
	w = argWQE(sq, arg+lastOffset, 6, 0)
	binary.BigEndian.PutUint32(w[76:], 0x01020304)
	binary.BigEndian.PutUint32(w[84:], 0x05060708)
	userPostGTA(t, m, mem, uar, sq, w)
	forward()
	if len(link.tx) != 2 || binary.BigEndian.Uint32(link.tx[1][26:]) != 0x01020304 || binary.BigEndian.Uint32(link.tx[1][30:]) != 0x05060708 {
		t.Fatal("runtime ARG immediates ignored")
	}
	ownerStatus(t, m, 0xa01, stcModify(uid, sid, 5, 0, 6, 0), 16, 6)
	binary.BigEndian.PutUint32(mem.data[0x30000:], m.cqs[1].producer)
	userPostGTA(t, m, mem, uar, sq, gtaWQE(sq, rtc, 8, true, frame))
	forward()
	if len(link.tx) != 2 {
		t.Fatal("deleted pattern still active")
	}
	mustCommand(t, m, 0xa01, stcModify(uid, sid, 5, 0, 6, 0))
	mustCommand(t, m, 0xa03, hwsRequest(uid, hwsPattern, pat, 16))
	mustCommand(t, m, 0xa03, hwsRequest(uid, hwsARG, arg, 16))
}
func TestHWSSTCActions(t *testing.T) {
	m, _ := bf4HWSManager(t)
	uid := steeringUID(t, m)
	in := hwsRequest(uid, 0x40, 0, 144)
	in[12], in[33] = 2, 0xa
	id := mustCommand(t, m, 0xa00, in)
	table := steeringRequest(uid, 64)
	table[16] = 4
	tid := mustCommand(t, m, 0x930, table)
	counter := mustCommand(t, m, 0x939, steeringRequest(uid, 16))
	for i, a := range []struct {
		action, position byte
		target           uint32
	}{{0x83, 3, 0}, {0, 5, 0}, {0x82, 3, tid}, {0x14, 0, counter}} {
		mustCommand(t, m, 0xa01, stcModify(uid, id, uint32(i), a.action, a.position, a.target))
		q := hwsRequest(uid, 0x40, id, 16)
		binary.BigEndian.PutUint32(q[12:], uint32(i))
		out := ownerStatus(t, m, 0xa02, q, 144, 0)
		if out[33] != 0xa || out[34] != a.position || out[35] != a.action || binary.BigEndian.Uint32(out[48:52]) != a.target || !allZero(out[16:24]) {
			t.Fatalf("invalid action query %x", out[16:52])
		}
	}
	destroy := steeringRequest(uid, 64)
	destroy[16] = 4
	binary.BigEndian.PutUint32(destroy[20:], tid)
	assertDestroyReference(t, m, 0x931, destroy)
	dc := steeringRequest(uid, 16)
	binary.BigEndian.PutUint32(dc[8:], counter)
	ownerStatus(t, m, 0x93a, dc, 16, 6)
	mustCommand(t, m, 0xa01, stcModify(uid, id, 2, 0x83, 3, 0))
	ownerStatus(t, m, 0x931, destroy, 16, 0)
	ownerStatus(t, m, 0xa03, hwsRequest(uid, 0x40, id, 16), 16, 0)
	ownerStatus(t, m, 0x93a, dc, 16, 0)
}
func TestHWSSTCValidationAndOwnership(t *testing.T) {
	m, _ := bf4HWSManager(t)
	uid, other := steeringUID(t, m), steeringUID(t, m)
	in := hwsRequest(uid, 0x40, 0, 144)
	in[12], in[33] = 2, 0xb
	id := mustCommand(t, m, 0xa00, in)
	valid := stcModify(uid, id, 1, 0x83, 3, 0)
	mustCommand(t, m, 0xa01, valid)
	q := hwsRequest(uid, 0x40, id, 16)
	binary.BigEndian.PutUint32(q[12:], 1)
	for _, at := range []int{4, 5, 16, 22, 24, 31, 32, 33, 36, 47, 48, 63, 64, 143} {
		bad := append([]byte(nil), valid...)
		bad[at] = 1
		ownerStatus(t, m, 0xa01, bad, 16, 3)
	}
	for _, selector := range []uint64{0, 2, 3, 1 << 63} {
		bad := append([]byte(nil), valid...)
		binary.BigEndian.PutUint64(bad[16:], selector)
		ownerStatus(t, m, 0xa01, bad, 16, 3)
	}
	for _, offset := range []uint32{4, 0x80000000, 0xffffffff} {
		ownerStatus(t, m, 0xa01, stcModify(uid, id, offset, 0x83, 3, 0), 16, 3)
	}
	for _, action := range []byte{0x10, 0xff} {
		ownerStatus(t, m, 0xa01, stcModify(uid, id, 1, action, 3, 0), 16, 2)
	}
	ownerStatus(t, m, 0xa01, stcModify(uid, id, 1, 0x81, 3, 0), 16, 3) // NIC TIR is invalid in the FDB.
	ownerStatus(t, m, 0xa01, stcModify(uid, id, 1, 0x80, 3, 0), 16, 3) // Indexed jump needs an allocated STE pool.
	ownerStatus(t, m, 0xa01, stcModify(uid, id, 1, 6, 3, 0), 16, 3)    // Recognized SET, malformed position/field.
	ownerStatus(t, m, 0xa01, stcModify(uid, id, 1, 0x83, 5, 0), 16, 3)
	ownerStatus(t, m, 0xa01, stcModify(uid, id+1, 0, 0x83, 3, 0), 16, 3)
	ownerStatus(t, m, 0xa01, stcModify(other, id, 1, 0x83, 3, 0), 16, 3)
	ownerStatus(t, m, 0xa01, stcModify(0, id, 1, 0x83, 3, 0), 16, 3)
	ownerStatus(t, m, 0xa01, valid[:64], 16, 3)
	out := ownerStatus(t, m, 0xa02, q, 144, 0)
	if out[35] != 0x83 || out[33] != 0xb {
		t.Fatal("invalid update changed descriptor")
	}
	clear(q[12:])
	out = ownerStatus(t, m, 0xa02, q, 144, 0)
	if out[35] != 0 {
		t.Fatal("neighbor slot changed")
	}
	// Default NOP slots used by OFED action.c, with strict zero parameters.
	for _, pos := range []byte{0, 5, 6, 7} {
		mustCommand(t, m, 0xa01, stcModify(uid, id, 0, 0, pos, 0))
	}
	ownerStatus(t, m, 0xa01, stcModify(uid, id, 0, 0, 3, 0), 16, 3)
	// Foreign FDB and own NIC tables cannot satisfy an FDB table reference.
	for _, spec := range []struct {
		owner uint16
		kind  byte
	}{{other, 4}, {uid, 0}} {
		table := steeringRequest(spec.owner, 64)
		table[16] = spec.kind
		tid := mustCommand(t, m, 0x930, table)
		ownerStatus(t, m, 0xa01, stcModify(uid, id, 1, 0x82, 3, tid), 16, 3)
	}
	foreignCounter := mustCommand(t, m, 0x939, steeringRequest(other, 16))
	ownerStatus(t, m, 0xa01, stcModify(uid, id, 1, 0x14, 0, foreignCounter), 16, 3)
	ownerStatus(t, m, 0xa01, stcModify(uid, id, 1, 0x14, 0, 0xffffff), 16, 3)
	ownerStatus(t, m, 0xa01, stcModify(uid, id, 1, 0x82, 3, 0xffffff), 16, 3)
	ownerStatus(t, m, 0xa03, hwsRequest(other, 0x40, id, 16), 16, 3)
	ownerStatus(t, m, 0xa03, hwsRequest(uid, 0x40, id, 16), 16, 0)
	ownerStatus(t, m, 0xa01, valid, 16, 5)
}
func TestDevXQueueOwnershipBoundsAndLifetime(t *testing.T) {
	m, _, uid, _, cqn, sqn, valid := devxQueueFixture(t)
	other := steeringUID(t, m)
	for _, op := range []uint16{0x401, 0x402, 0x906, 0x907} {
		in := steeringRequest(other, 16)
		id := sqn
		size := 16
		if op < 0x900 {
			id = cqn
		}
		if op == 0x402 || op == 0x907 {
			size = 272
		}
		binary.BigEndian.PutUint32(in[8:], id)
		ownerStatus(t, m, op, in, size, 5)
	}
	before := len(m.objects)
	for _, at := range []int{8, 16, 32, 33, 34, 36, 44, 64, 80, 81, 84, 88, 92, 112, 114, 116, 119, 136, 271} {
		bad := append([]byte(nil), valid...)
		bad[at] ^= 0x80
		ownerStatus(t, m, 0x904, bad, 16, 3)
	}
	foreignPD := mustCommand(t, m, 0x800, steeringRequest(other, 16))
	foreignUAR := mustCommand(t, m, 0x802, steeringRequest(other, 16))
	for _, ref := range []struct {
		name string
		id   uint32
	}{{"pd", foreignPD}, {"uar_page", foreignUAR}} {
		bad := append([]byte(nil), valid...)
		set(bad[80:], "wq", ref.name, uint64(ref.id))
		ownerStatus(t, m, 0x904, bad, 16, 3)
	}
	foreignMemory := queueUMEM(t, m, other, 0x60001)
	for _, at := range []int{120, 124} {
		bad := append([]byte(nil), valid...)
		binary.BigEndian.PutUint32(bad[at:], foreignMemory)
		ownerStatus(t, m, 0x904, bad, 16, 3)
	}
	for _, offset := range []uint64{8, 4096, ^uint64(0)} {
		bad := append([]byte(nil), valid...)
		binary.BigEndian.PutUint64(bad[128:], offset)
		ownerStatus(t, m, 0x904, bad, 16, 3)
	}
	bad := append([]byte(nil), valid...)
	set(bad[80:], "wq", "log_wq_sz", 7)
	ownerStatus(t, m, 0x904, bad, 16, 3)
	unreadable := queueUMEM(t, m, uid, 0x60002)
	bad = append([]byte(nil), valid...)
	binary.BigEndian.PutUint32(bad[124:], unreadable)
	ownerStatus(t, m, 0x904, bad, 16, 3)
	if len(m.objects) != before {
		t.Fatal("failed creation allocated SQ")
	}
	for _, at := range []int{120, 124} {
		free := steeringRequest(uid, 16)
		copy(free[8:12], valid[at:at+4])
		ownerStatus(t, m, 0xa0a, free, 16, 6)
	}
	freeCQ := steeringRequest(uid, 16)
	binary.BigEndian.PutUint32(freeCQ[8:], cqn)
	ownerStatus(t, m, 0x401, freeCQ, 16, 6)
	freeSQ := steeringRequest(uid, 16)
	binary.BigEndian.PutUint32(freeSQ[8:], sqn)
	ownerStatus(t, m, 0x906, freeSQ, 16, 0)
	ownerStatus(t, m, 0x401, freeCQ, 16, 0)
	for _, at := range []int{120, 124} {
		free := steeringRequest(uid, 16)
		copy(free[8:12], valid[at:at+4])
		ownerStatus(t, m, 0xa0a, free, 16, 0)
	}
	ownerStatus(t, m, 0x904, valid, 16, 3)
}
