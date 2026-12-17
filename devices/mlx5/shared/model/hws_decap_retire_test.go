// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestHWSLiveIPv6VXLANDecapRetirement(t *testing.T) {
	m, mem, link, sqn, rtc, table := gtaFixture(t)
	post := func(w []byte) {
		cq := get32(m.objects[resourceKey{0x904, sqn}].context, "sqc", "cqn")
		binary.BigEndian.PutUint32(mem.data[0x30000:], m.cqs[cq].producer)
		postGTA(t, m, mem, sqn, w)
	}
	stc := binary.BigEndian.Uint32(m.hwsLeaves[resourceKey{hwsRTC, rtc}].context[32:36])
	decap := stcModify(0, stc, 2, 9, 5, 0x58001300)
	mustCommand(t, m, 0xa01, decap)
	counter := mustCommand(t, m, 0x939, make([]byte, 16))
	mustCommand(t, m, 0xa01, stcModify(0, stc, 0, 0x14, 0, counter))
	inner := patternUDP(t)
	frame := make([]byte, 70+len(inner))
	binary.BigEndian.PutUint16(frame[12:], 0x86dd)
	frame[14], frame[20], frame[21] = 0x60, 17, 64
	binary.BigEndian.PutUint16(frame[18:], uint16(16+len(inner)))
	binary.BigEndian.PutUint16(frame[54:], 12345)
	binary.BigEndian.PutUint16(frame[56:], 4789)
	binary.BigEndian.PutUint16(frame[58:], uint16(16+len(inner)))
	frame[62], frame[68] = 8, 42
	copy(frame[70:], inner)
	install := func(index uint16) { post(gtaWQE(sqn, rtc, index, false, frame)) }
	install(0)
	gtaRoot(t, m, table)
	forward := func(want int) {
		t.Helper()
		if _, err := m.forwardHWSForTest(hostVport, frame); err != nil {
			t.Fatal(err)
		}
		if len(link.tx) != want {
			t.Fatalf("sent%d want%d", len(link.tx), want)
		}
	}
	forward(1)
	if !bytes.Equal(link.tx[0], inner) {
		t.Fatal("IPv6 VXLAN decap failed")
	}
	mustCommand(t, m, 0xa01, stcModify(0, stc, 2, 0x83, 3, 0))
	forward(1)
	if m.flowCounters[counter].packets != 2 {
		t.Fatal("retirement lost counter")
	}
	mustCommand(t, m, 0xa01, stcModify(0, stc, 1, 0x83, 3, 0))
	mustCommand(t, m, 0xa01, stcModify(0, stc, 1, 0x86, 3, 0))
	forward(1)
	ownerStatus(t, m, 0xa01, decap, 16, 6)
	post(gtaWQE(sqn, rtc, 2, true, frame))
	mustCommand(t, m, 0xa01, decap)
	install(4)
	forward(2)
	if !bytes.Equal(link.tx[1], inner) {
		t.Fatal("safe decap action reuse failed")
	}
	post(gtaWQE(sqn, rtc, 6, true, frame))
	mustCommand(t, m, 0xa01, stcModify(0, stc, 2, 0, 5, 0))
}
