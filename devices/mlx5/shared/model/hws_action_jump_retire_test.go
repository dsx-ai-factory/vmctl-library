// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"testing"
)

func TestHWSLiveActionSTEJumpRetirement(t *testing.T) {
	m, mem, link, sqn, rtc, table := gtaFixture(t)
	post := func(w []byte) {
		t.Helper()
		cq := get32(m.objects[resourceKey{0x904, sqn}].context, "sqc", "cqn")
		binary.BigEndian.PutUint32(mem.data[0x30000:], m.cqs[cq].producer)
		postGTA(t, m, mem, sqn, w)
	}
	parent := m.hwsLeaves[resourceKey{hwsRTC, rtc}]
	stc := binary.BigEndian.Uint32(parent.context[32:])
	action := rtcRequest(t, m, 0, 0xb)
	binary.BigEndian.PutUint32(action[32:], binary.BigEndian.Uint32(parent.context[16:20])&0xffffff)
	action[32] |= 0x40
	binary.BigEndian.PutUint32(action[44:], 0)
	aSTC := hwsRequest(0, hwsSTC, 0, 144)
	aSTC[12], aSTC[33] = 3, 0xb
	aid := mustCommand(t, m, 0xa00, aSTC)
	binary.BigEndian.PutUint32(action[48:], aid)
	for i, pos := range []byte{0, 3, 5, 6, 7} {
		kind := byte(0)
		if i == 1 {
			kind = 0x86
		}
		mustCommand(t, m, 0xa01, stcModify(0, aid, uint32(i), kind, pos, 0))
	}
	artc := mustCommand(t, m, 0xa00, action)
	pool := binary.BigEndian.Uint32(action[52:])
	frame := patternUDP(t)
	post(gtaWQE(sqn, artc, 0, false, frame))
	jump := stcModify(0, stc, 1, 0x80, 3, pool)
	mustCommand(t, m, 0xa01, jump)
	counter := mustCommand(t, m, 0x939, make([]byte, 16))
	mustCommand(t, m, 0xa01, stcModify(0, stc, 0, 0x14, 0, counter))
	post(gtaWQE(sqn, rtc, 2, false, frame))
	gtaRoot(t, m, table)
	forward := func(n int) {
		t.Helper()
		if _, err := m.forwardHWSForTest(hostVport, frame); err != nil {
			t.Fatal(err)
		}
		if len(link.tx) != n {
			t.Fatalf("sent%d want%d", len(link.tx), n)
		}
	}
	forward(1)
	if !m.stcReferences(0x80, pool, 1) {
		t.Fatal("live jump did not pin target")
	}
	mustCommand(t, m, 0xa01, stcModify(0, stc, 1, 0x83, 3, 0))
	forward(1)
	if m.flowCounters[counter].packets != 2 || m.stcReferences(0x80, pool, 1) {
		t.Fatal("retired jump lost counter or target reference")
	}
	ownerStatus(t, m, 0xa01, jump, 16, 6)
	// Restoring a terminal must not restore the cached action-STE pointer.
	mustCommand(t, m, 0xa01, stcModify(0, stc, 1, 0x86, 3, 0))
	forward(1)
	post(gtaWQE(sqn, rtc, 4, true, frame))
	mustCommand(t, m, 0xa01, jump)
	post(gtaWQE(sqn, rtc, 6, false, frame))
	forward(2)
	post(gtaWQE(sqn, rtc, 8, true, frame))
	mustCommand(t, m, 0xa01, stcModify(0, stc, 1, 0x83, 3, 0))
	post(gtaWQE(sqn, artc, 10, true, frame))
}
