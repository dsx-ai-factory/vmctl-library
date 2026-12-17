// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"testing"
)

func TestHWSActiveTerminalSTCReuse(t *testing.T) {
	for _, repeat := range []bool{false, true} {
		t.Run(map[bool]string{false: "drop-and-reuse", true: "identical-update"}[repeat], func(t *testing.T) {
			m, mem, link, sqn, rtc, table := gtaFixture(t)
			stc := binary.BigEndian.Uint32(m.hwsLeaves[resourceKey{hwsRTC, rtc}].context[32:36])
			frame := ethernetFrame()
			postGTA(t, m, mem, sqn, gtaWQE(sqn, rtc, 0, false, frame))
			root := make([]byte, 64)
			root[16] = 4
			binary.BigEndian.PutUint32(root[20:], table)
			mustCommand(t, m, 0x92f, root)
			forward := func(want int) {
				t.Helper()
				if _, err := m.forwardHWSForTest(hostVport, frame); err != nil {
					t.Fatal(err)
				}
				if len(link.tx) != want {
					t.Fatalf("forwarded %d packets, want %d", len(link.tx), want)
				}
			}
			forward(1)
			wire := stcModify(0, stc, 1, 0x86, 3, 0)
			if repeat {
				mustCommand(t, m, 0xa01, wire)
				forward(2)
				return
			}
			// DOCA retires the destination by changing its HIT STC to DROP
			// while the rule still exists, then reuses that STC on port add.
			mustCommand(t, m, 0xa01, stcModify(0, stc, 1, 0x83, 3, 0))
			forward(1)
			mustCommand(t, m, 0xa01, wire)
			forward(2)
			// A rejected new destination must leave the active action intact.
			ownerStatus(t, m, 0xa01, stcModify(0, stc, 1, 0x85, 3, 0x7fff), 16, 3)
			forward(3)
			query := hwsRequest(0, hwsSTC, stc, 16)
			binary.BigEndian.PutUint32(query[12:], 1)
			out := ownerStatus(t, m, 0xa02, query, 144, 0)
			if out[35] != 0x86 {
				t.Fatal("rejected destination changed STC descriptor")
			}
		})
	}
}
