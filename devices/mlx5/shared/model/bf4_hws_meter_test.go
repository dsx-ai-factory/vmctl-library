//go:build !connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"testing"
	"time"
)

func ownedMeterRequest(uid uint16, pd uint32, log byte) []byte {
	in := hwsRequest(uid, meterObjectType, 0, 144)
	in[12] = log
	binary.BigEndian.PutUint32(in[32:], pd)
	return in
}
func meterWQE(id uint32) []byte {
	w := make([]byte, 128)
	w[0], w[3], w[7], w[11] = 2, 0x2d, 8, 8
	w[6] = 1 // SQ 1
	binary.BigEndian.PutUint32(w[12:16], id)
	w[28], w[29], w[31] = 0x40, 0x11, 0x40
	binary.BigEndian.PutUint64(w[56:64], 0x80ffffff00000000)
	w[64], w[72], w[73], w[74], w[75] = 0xa3, 7, 2, 20, 1
	return w
}
func ownedMeterWQE(sq, id uint32, index uint16) []byte {
	w := meterWQE(id)
	binary.BigEndian.PutUint32(w[4:], sq<<8|8)
	binary.BigEndian.PutUint16(w[1:], index)
	binary.BigEndian.PutUint64(w[56:], ^uint64(0))
	clear(w[64:])
	for _, at := range []int{64, 96} {
		w[at], w[at+8], w[at+9], w[at+10] = 0xa3, 7, 1, 20
	}
	return w
}

func TestBF4HWSMeterQueuedColorAndLifetime(t *testing.T) {
	for _, pair := range []byte{0, 1} {
		m, mem, link, uid, uar, sq, rtc, target, root, group := userEntryFixture(t)
		pd := get32(m.objects[resourceKey{0x904, sq}].context[48:], "wq", "pd")
		meter := mustCommand(t, m, 0xa00, ownedMeterRequest(uid, pd, 1))
		userPostGTA(t, m, mem, uar, sq, ownedMeterWQE(sq, meter+1, 0))
		sid := binary.BigEndian.Uint32(m.hwsLeaves[resourceKey{hwsRTC, rtc}].context[32:])
		st := stcModify(uid, sid, 5, 0x12, 6, meter)
		st[52] = 0x52
		mustCommand(t, m, 0xa01, st)
		next := graphTable(t, m, uid, 2, false)
		grp := steeringRequest(uid, 1024)
		grp[16], grp[63] = 4, 8
		binary.BigEndian.PutUint32(grp[20:], next)
		binary.BigEndian.PutUint32(grp[64+216:], 0xff)
		gid := mustCommand(t, m, 0x933, grp)
		rule := managedRule(next, gid, 0, 4, 0, 0, 4, 0, uplinkVport)
		binary.BigEndian.PutUint16(rule[2:], uid)
		binary.BigEndian.PutUint32(section(rule[64:], "flow_context", "match_value")[216:], 2)
		mustCommand(t, m, 0x936, rule)
		mustCommand(t, m, 0xa01, stcModify(uid, sid, 6, 0x82, 3, next))
		frame := ethernetFrame()
		w := gtaWQE(sq, rtc, 2, false, frame)
		binary.BigEndian.PutUint32(w[20:], 3<<29)
		binary.BigEndian.PutUint32(w[24:], 6)
		binary.BigEndian.PutUint32(w[32:], 5)
		clear(w[36:40])
		binary.BigEndian.PutUint32(w[88:], 1)
		binary.BigEndian.PutUint32(w[92:], 4|uint32(pair)) // RED input; color-blind profile starts GREEN.
		userPostGTA(t, m, mem, uar, sq, w)
		if mem.data[0x4007f] != 0 {
			t.Fatal("meter rule programming failed")
		}
		mustCommand(t, m, 0x936, entryJump(0, root, group, target))
		var metadata [32]byte
		binary.BigEndian.PutUint32(metadata[8:], 0xa5a5a5fc)
		match, _, _ := m.ingressMatchMetadata(hostVport, 0, frame, &metadata)
		evaluation := flowEvaluation{octets: uint64(len(frame)), now: time.Unix(1, 0)}
		effects := flowWalkEffects{evaluation: &evaluation, applyMeters: true}
		packet := flowPacket{frame: frame}
		hit, result, end, err := m.walkPacketFlowResult(root, match, &effects, &packet)
		evaluation.discard() // A speculative match must not charge a packet.
		if err != nil || end != flowHit || hit.destination != uplinkVport || binary.BigEndian.Uint32(result[216:]) != 0xa5a5a502 {
			t.Fatalf("policer result end=%v err=%v C5=%x", end, err, result[216:220])
		}
		m.forwardManagedMetadata(hostVport, 0, frame, &metadata, 0, 0)
		m.forwardManagedMetadata(hostVport, 0, frame, &metadata, 0, 0)
		if len(link.tx) != 1 {
			t.Fatalf("one-packet token budget forwarded %d", len(link.tx))
		}
		ownerStatus(t, m, 0xa03, hwsRequest(uid, meterObjectType, meter, 16), 16, 6)
		ownerStatus(t, m, 0xa01, stcModify(uid, sid, 5, 0, 6, 0), 16, 6)
		userPostGTA(t, m, mem, uar, sq, ownedMeterWQE(sq, meter+1, 4))
		m.forwardManagedMetadata(hostVport, 0, frame, &metadata, 0, 0)
		if len(link.tx) != 2 {
			t.Fatal("queued parameter update did not reset credits")
		}
		userPostGTA(t, m, mem, uar, sq, gtaWQE(sq, rtc, 6, true, frame))
		mustCommand(t, m, 0xa01, stcModify(uid, sid, 5, 0, 6, 0))
		mustCommand(t, m, 0xa03, hwsRequest(uid, meterObjectType, meter, 16))
	}
}
