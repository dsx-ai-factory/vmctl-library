// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: Apache-2.0
package model

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestHWSLiveVLANRemovalRetirement(t *testing.T) {
	m, mem, link, sqn, rtc, table := gtaFixture(t)
	stc := binary.BigEndian.Uint32(m.hwsLeaves[resourceKey{hwsRTC, rtc}].context[32:36])
	pop := stcModify(0, stc, 2, 8, 5, 0x70020002)
	mustCommand(t, m, 0xa01, pop)
	plain := ethernetFrame()
	tagged := append(bytes.Clone(plain[:12]), 0x81, 0, 0, 5)
	tagged = append(tagged, plain[12:]...)
	postGTA(t, m, mem, sqn, gtaWQE(sqn, rtc, 0, false, tagged))
	root := make([]byte, 64)
	root[16] = 4
	binary.BigEndian.PutUint32(root[20:], table)
	mustCommand(t, m, 0x92f, root)
	forward := func(want int) {
		t.Helper()
		if _, err := m.forwardHWSForTest(hostVport, tagged); err != nil {
			t.Fatal(err)
		}
		if len(link.tx) != want {
			t.Fatalf("packets%d want%d", len(link.tx), want)
		}
	}
	forward(1)
	if !bytes.Equal(link.tx[0], plain) {
		t.Fatal("VLAN action did not execute before retirement")
	}
	// Captured vendor cleanup replaces live REMOVE_WORDS/DW5 by DROP/DW3.
	mustCommand(t, m, 0xa01, stcModify(0, stc, 2, 0x83, 3, 0))
	forward(1)
	// Updates to another shared terminal must not revive a retired edit.
	mustCommand(t, m, 0xa01, stcModify(0, stc, 1, 0x83, 3, 0))
	mustCommand(t, m, 0xa01, stcModify(0, stc, 1, 0x86, 3, 0))
	forward(1)
	ownerStatus(t, m, 0xa01, pop, 16, 6)
	// Once the old rule is removed, the slot is free for ordinary reuse.
	postGTA(t, m, mem, sqn, gtaWQE(sqn, rtc, 2, true, tagged))
	mustCommand(t, m, 0xa01, pop)
	postGTA(t, m, mem, sqn, gtaWQE(sqn, rtc, 4, false, tagged))
	forward(2)
	if !bytes.Equal(link.tx[1], plain) {
		t.Fatal("reused VLAN action did not execute")
	}
}
