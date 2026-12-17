// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package model

import (
	"encoding/binary"
	"testing"
)

func TestHWSMissingDeactivateReportsStatusAndRetainsReadyQueue(t *testing.T) {
	for _, signaled := range []bool{false, true} {
		t.Run(map[bool]string{false: "unsignaled", true: "signaled"}[signaled], func(t *testing.T) {
			m, mem, _, sqn, rtc, _ := gtaFixture(t)
			sq := m.objects[resourceKey{0x904, sqn}]
			w := gtaWQE(sqn, rtc, 0, true, ethernetFrame())
			if !signaled {
				w[11] = 0
			}
			postGTA(t, m, mem, sqn, w)
			if mem.data[0x4003f]>>4 != 0 || binary.BigEndian.Uint32(mem.data[0x4002c:]) != 0x80000002 {
				t.Fatal("missing deactivate did not report DISABLE_FLOW_FAIL in a request CQE")
			}
			if sq.consumer != 2 || getField(sq.context, sqcState) != 1 {
				t.Fatal("operation failure did not consume the WQE on a ready SQ")
			}
			if len(m.hwsLeaves[resourceKey{hwsRTC, rtc}].entries) != 0 {
				t.Fatal("failed deletion changed the table")
			}
			binary.BigEndian.PutUint32(mem.data[0x30000:], 1)
			postGTA(t, m, mem, sqn, gtaWQE(sqn, rtc, 2, false, ethernetFrame()))
			if sq.consumer != 4 || len(m.hwsLeaves[resourceKey{hwsRTC, rtc}].entries) != 1 || mem.data[0x4007f]>>4 != 0 || binary.BigEndian.Uint32(mem.data[0x4006c:]) != 0 {
				t.Fatal("a valid activation could not follow the failed deletion without resetting the SQ")
			}
		})
	}
}

func TestHWSMissingDeactivateStillValidatesDescriptorAndOwnership(t *testing.T) {
	for _, bad := range []string{"descriptor", "rtc", "owner", "pd"} {
		t.Run(bad, func(t *testing.T) {
			m, mem, _, sqn, rtc, _ := gtaFixture(t)
			w := gtaWQE(sqn, rtc, 0, true, ethernetFrame())
			leaf := m.hwsLeaves[resourceKey{hwsRTC, rtc}]
			switch bad {
			case "descriptor":
				w[20] = 1
			case "rtc":
				binary.BigEndian.PutUint32(w[12:], ^uint32(0))
			case "owner":
				leaf.owner++
			case "pd":
				leaf.context[19] ^= 1
			}
			postGTA(t, m, mem, sqn, w)
			sq := m.objects[resourceKey{0x904, sqn}]
			if mem.data[0x4003f]>>4 != 0xd || getField(sq.context, sqcState) != 3 || sq.consumer != 0 {
				t.Fatal("invalid WQE was downgraded to a nonfatal table-operation result")
			}
		})
	}
}

func TestHWSMissingDeactivateCompletionDMAIsAtomic(t *testing.T) {
	m, mem, _, sqn, rtc, _ := gtaFixture(t)
	copy(mem.data[0x50000:], gtaWQE(sqn, rtc, 0, true, ethernetFrame()))
	binary.BigEndian.PutUint32(mem.data[0x31004:], 2)
	mem.failWrite = 0x4003f
	var db [8]byte
	binary.BigEndian.PutUint32(db[4:], sqn<<8|1)
	if err := m.Write(2<<12|0x800, binary.LittleEndian.Uint64(db[:]), 8); err != nil {
		t.Fatal(err)
	}
	if err := m.HandleEvents(); err == nil {
		t.Fatal("hidden status CQE publication failure")
	}
	sq := m.objects[resourceKey{0x904, sqn}]
	if sq.consumer != 0 || getField(sq.context, sqcState) != 3 {
		t.Fatalf("unpublished operation status: consumer=%d state=%d producer=%d", sq.consumer, getField(sq.context, sqcState), m.cqs[get32Field(sq.context, sqcCqn)].producer)
	}
	mem.failWrite = ^uint64(0)
	resetGTAQueue(t, m, sqn)
	ringOwnedSQ(t, m, 2, sqn)
	if sq.consumer != 2 || getField(sq.context, sqcState) != 1 || binary.BigEndian.Uint32(mem.data[0x4002c:]) != 0x80000002 {
		t.Fatal("status CQE could not retry after DMA error recovery")
	}
}
