// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestHWSLiveTaggedGREInsertionRetirement(t *testing.T) {
	m, mem, link, sqn, rtc, table := gtaFixture(t)
	post := func(w []byte) {
		cq := get32(m.objects[resourceKey{0x904, sqn}].context, "sqc", "cqn")
		binary.BigEndian.PutUint32(mem.data[0x30000:], m.cqs[cq].producer)
		postGTA(t, m, mem, sqn, w)
	}
	stc := binary.BigEndian.Uint32(m.hwsLeaves[resourceKey{hwsRTC, rtc}].context[32:36])
	pd := get32(m.objects[resourceKey{0x904, sqn}].context[48:], "wq", "pd")
	arg := mustCommand(t, m, 0xa00, argRequest(0, pd, 0))
	header := make([]byte, 46)
	binary.BigEndian.PutUint16(header[12:], 0x8100)
	binary.BigEndian.PutUint16(header[14:], 0xa005)
	binary.BigEndian.PutUint16(header[16:], 0x800)
	header[18], header[26], header[27] = 0x45, 64, 47
	binary.BigEndian.PutUint16(header[38:], 0x2000)
	binary.BigEndian.PutUint16(header[40:], 0x6558)
	binary.BigEndian.PutUint32(header[42:], 42)
	w := argWQE(sqn, arg, 0, 0)
	copy(w[64:], header)
	post(w)
	insert := stcModify(0, stc, 3, 0xb, 6, 0x48000017)
	binary.BigEndian.PutUint32(insert[52:], arg)
	mustCommand(t, m, 0xa01, insert)
	counter := mustCommand(t, m, 0x939, make([]byte, 16))
	mustCommand(t, m, 0xa01, stcModify(0, stc, 0, 0x14, 0, counter))
	frame := patternUDP(t)
	install := func(index uint16) {
		w := gtaWQE(sqn, rtc, index, false, frame)
		binary.BigEndian.PutUint32(w[20:], 3<<29)
		clear(w[36:40])
		post(w)
	}
	install(2)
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
	if len(link.tx[0]) != 46+len(frame) || !bytes.Equal(link.tx[0][46:], frame) || binary.BigEndian.Uint32(link.tx[0][42:]) != 42 {
		t.Fatal("GRE insertion did not execute")
	}
	assertDestroyReference(t, m, 0xa03, hwsRequest(0, hwsARG, arg, 16))
	// Captured vendor cleanup retires the live DW6 insertion to DW3 DROP.
	mustCommand(t, m, 0xa01, stcModify(0, stc, 3, 0x83, 3, 0))
	forward(1)
	if m.flowCounters[counter].packets != 2 {
		t.Fatal("retirement lost counter")
	}
	// Updating another shared terminal must not revive a retired packet edit.
	mustCommand(t, m, 0xa01, stcModify(0, stc, 1, 0x83, 3, 0))
	mustCommand(t, m, 0xa01, stcModify(0, stc, 1, 0x86, 3, 0))
	forward(1)
	// DROP no longer reads ARG bytes, so the old binding can be released.
	mustCommand(t, m, 0xa03, hwsRequest(0, hwsARG, arg, 16))
	arg = mustCommand(t, m, 0xa00, argRequest(0, pd, 0))
	binary.BigEndian.PutUint32(header[42:], 43)
	w = argWQE(sqn, arg, 4, 0)
	copy(w[64:], header)
	post(w)
	binary.BigEndian.PutUint32(insert[52:], arg)
	ownerStatus(t, m, 0xa01, insert, 16, 6)
	forward(1)
	post(gtaWQE(sqn, rtc, 6, true, frame))
	mustCommand(t, m, 0xa01, insert)
	install(8)
	forward(2)
	if !bytes.Equal(link.tx[1][46:], frame) || binary.BigEndian.Uint32(link.tx[1][42:]) != 43 {
		t.Fatal("safe action reuse failed")
	}
	post(gtaWQE(sqn, rtc, 10, true, frame))
	mustCommand(t, m, 0xa01, stcModify(0, stc, 3, 0, 6, 0))
	mustCommand(t, m, 0xa03, hwsRequest(0, hwsARG, arg, 16))
}
