// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"fmt"
	"testing"
)

func TestHWSLiveUDPPortSetRetirement(t *testing.T) {
	for _, field := range []uint16{0xb, 0xc} {
		t.Run(fmt.Sprintf("field%x", field), func(t *testing.T) {
			m, mem, link, sqn, rtc, table := gtaFixture(t)
			m.ResourceTrace = t.Logf
			stc := binary.BigEndian.Uint32(m.hwsLeaves[resourceKey{hwsRTC, rtc}].context[32:36])
			// Captured FDB SET TTL/DW6, 16-bit runtime operand in STE DW7.
			request := stcModify(0, stc, 3, 6, 6, uint32(0x1000|field)<<16|16)
			binary.BigEndian.PutUint32(request[52:], 0xffff)
			mustCommand(t, m, 0xa01, request)
			counter := mustCommand(t, m, 0x939, make([]byte, 16))
			mustCommand(t, m, 0xa01, stcModify(0, stc, 0, 0x14, 0, counter))
			frame := ethernetFrame()
			binary.BigEndian.PutUint16(frame[12:], 0x800)
			clear(frame[14:])
			frame[14], frame[22], frame[23] = 0x45, 64, 17
			binary.BigEndian.PutUint16(frame[38:], 20)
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
			install(0, 4051)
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
			at := 34
			if field == 0xc {
				at = 36
			}
			forward(1)
			if binary.BigEndian.Uint16(link.tx[0][at:]) != 4051 {
				t.Fatal("UDP port SET did not execute")
			}
			mustCommand(t, m, 0xa01, stcModify(0, stc, 3, 0x83, 3, 0))
			forward(1)
			if m.flowCounters[counter].packets != 2 {
				t.Fatal("retirement lost counter")
			}
			mustCommand(t, m, 0xa01, stcModify(0, stc, 1, 0x83, 3, 0))
			mustCommand(t, m, 0xa01, stcModify(0, stc, 1, 0x86, 3, 0))
			forward(1)
			ownerStatus(t, m, 0xa01, request, 16, 6)
			postGTA(t, m, mem, sqn, gtaWQE(sqn, rtc, 2, true, frame))
			mustCommand(t, m, 0xa01, request)
			install(4, 4050)
			forward(2)
			if binary.BigEndian.Uint16(link.tx[1][at:]) != 4050 {
				t.Fatal("safe reuse did not consume fresh UDP port operand")
			}
		})
	}
}
