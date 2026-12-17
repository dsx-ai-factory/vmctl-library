// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"fmt"
	"testing"
)

func TestHWSLiveIPv4SetRetirement(t *testing.T) {
	for _, field := range []uint16{0x15, 0x16} {
		t.Run(fmt.Sprintf("field%x", field), func(t *testing.T) {
			m, mem, link, sqn, rtc, table := gtaFixture(t)
			m.ResourceTrace = t.Logf
			stc := binary.BigEndian.Uint32(m.hwsLeaves[resourceKey{hwsRTC, rtc}].context[32:36])
			// Captured FDB SET OUT_SIPV4/DW6. The operand comes from STE DW7.
			request := stcModify(0, stc, 3, 6, 6, uint32(0x1000|field)<<16)
			binary.BigEndian.PutUint32(request[52:], 0xffffffff)
			mustCommand(t, m, 0xa01, request)
			frame := ethernetFrame()
			binary.BigEndian.PutUint16(frame[12:], 0x800)
			clear(frame[14:])
			frame[14], frame[22], frame[23], frame[46] = 0x45, 64, 6, 0x50
			binary.BigEndian.PutUint16(frame[16:], 40)
			binary.BigEndian.PutUint32(frame[26:], 0x01010107)
			binary.BigEndian.PutUint32(frame[30:], 0x01010108)
			install := func(index uint16, value uint32) {
				w := gtaWQE(sqn, rtc, index, false, frame)
				binary.BigEndian.PutUint32(w[20:], 3<<29)
				clear(w[36:40])
				binary.BigEndian.PutUint32(w[92:], value)
				postGTA(t, m, mem, sqn, w)
			}
			install(0, 0xcb007105)
			gtaRoot(t, m, table)
			forward := func(want int) {
				t.Helper()
				if _, err := m.forwardHWSForTest(hostVport, frame); err != nil {
					t.Fatal(err)
				}
				if len(link.tx) != want {
					t.Fatalf("packets%d want%d", len(link.tx), want)
				}
			}
			at := 26
			if field == 0x16 {
				at = 30
			}
			forward(1)
			if binary.BigEndian.Uint32(link.tx[0][at:]) != 0xcb007105 {
				t.Fatal("IPv4 SET did not execute")
			}
			mustCommand(t, m, 0xa01, stcModify(0, stc, 3, 0x83, 3, 0))
			forward(1)
			mustCommand(t, m, 0xa01, stcModify(0, stc, 1, 0x83, 3, 0))
			mustCommand(t, m, 0xa01, stcModify(0, stc, 1, 0x86, 3, 0))
			forward(1)
			ownerStatus(t, m, 0xa01, request, 16, 6)
			postGTA(t, m, mem, sqn, gtaWQE(sqn, rtc, 2, true, frame))
			mustCommand(t, m, 0xa01, request)
			install(4, 0)
			forward(2)
			if binary.BigEndian.Uint32(link.tx[1][at:]) != 0 {
				t.Fatal("safe reuse did not consume fresh zero operand")
			}
		})
	}
}
