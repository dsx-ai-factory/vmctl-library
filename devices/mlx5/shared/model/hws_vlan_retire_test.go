// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestHWSLiveInlineVLANInsertRetirement(t *testing.T) {
	m, mem, link, sqn, rtc, table := gtaFixture(t)
	post := func(w []byte) {
		t.Helper()
		cq := get32(m.objects[resourceKey{0x904, sqn}].context, "sqc", "cqn")
		binary.BigEndian.PutUint32(mem.data[0x30000:], m.cqs[cq].producer)
		postGTA(t, m, mem, sqn, w)
	}
	stc := binary.BigEndian.Uint32(m.hwsLeaves[resourceKey{hwsRTC, rtc}].context[32:36])
	insert := stcModify(0, stc, 3, 0x0b, 6, 0x44000602)
	mustCommand(t, m, 0xa01, insert)
	counter := mustCommand(t, m, 0x939, make([]byte, 16))
	mustCommand(t, m, 0xa01, stcModify(0, stc, 0, 0x14, 0, counter))
	frame := patternUDP(t)
	want := append(bytes.Clone(frame[:12]), 0x81, 0, 0, 7)
	want = append(want, frame[12:]...)
	install := func(index uint16) {
		w := gtaWQE(sqn, rtc, index, false, frame)
		binary.BigEndian.PutUint32(w[20:], 3<<29)
		clear(w[36:40])
		binary.BigEndian.PutUint32(w[92:], 0x81000007)
		post(w)
	}
	install(0)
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
	if !bytes.Equal(link.tx[0], want) {
		t.Fatal("VLAN insertion bytes")
	}
	mustCommand(t, m, 0xa01, stcModify(0, stc, 3, 0x83, 3, 0))
	forward(1)
	if m.flowCounters[counter].packets != 2 {
		t.Fatal("retired rule lost counter")
	}
	// A terminal slot can be restored independently, but cannot revive a
	// retired packet edit. Its inline slot remains pinned by the stale rule.
	mustCommand(t, m, 0xa01, stcModify(0, stc, 1, 0x83, 3, 0))
	mustCommand(t, m, 0xa01, stcModify(0, stc, 1, 0x86, 3, 0))
	forward(1)
	ownerStatus(t, m, 0xa01, insert, 16, 6)
	post(gtaWQE(sqn, rtc, 2, true, frame))
	mustCommand(t, m, 0xa01, insert)
	install(4)
	forward(2)
	if !bytes.Equal(link.tx[1], want) {
		t.Fatal("safe VLAN insertion reuse")
	}
	post(gtaWQE(sqn, rtc, 6, true, frame))
	mustCommand(t, m, 0xa01, stcModify(0, stc, 3, 0, 6, 0))
}
