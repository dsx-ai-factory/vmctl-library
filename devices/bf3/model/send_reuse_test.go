// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"testing"
)

func sendReuseFixture(tb testing.TB, size, mss int) (*Model, *memory, *nicObject, *allocationForwardLink) {
	tb.Helper()
	m, mem, sq, _ := receiveAllocationFixture(tb, size, 6)
	clear(sq.context)
	set(sq.context, "sqc", "cqn", 1)
	set(sq.context, "sqc", "state", 1)
	set(sq.context[48:], "wq", "pd", 1)
	set(sq.context[48:], "wq", "dbr_addr", 0x30010)
	frame := allocationTCPFrame(size)
	copy(mem.data[0x60000:], frame)
	for slot := range 4 {
		wqe := mem.data[0x50000+slot*64:][:64]
		clear(wqe)
		wqe[3], wqe[11] = 0x0a, 8
		if mss != 0 {
			wqe[3] = 0x0e
			binary.BigEndian.PutUint16(wqe[22:], uint16(mss))
		}
		binary.BigEndian.PutUint32(wqe[4:], 1<<8|3)
		binary.BigEndian.PutUint32(wqe[32:], uint32(size))
		binary.BigEndian.PutUint32(wqe[36:], 0x144)
		binary.BigEndian.PutUint64(wqe[40:], 0x60000)
	}
	link := &allocationForwardLink{}
	m.SetPacketLink(link)
	m.port.admin, m.port.vportAdmin, m.port.eswAdmin = 1, 1, 1
	return m, mem, sq, link
}

func postReuseSend(mem *memory, sq *nicObject) {
	wqe := mem.data[0x50000+int(sq.consumer&3)*64:][:64]
	binary.BigEndian.PutUint16(wqe[1:], uint16(sq.consumer))
	binary.BigEndian.PutUint32(mem.data[0x30014:], (sq.consumer+1)&0xffff)
}

func sendReuseCycle(tb testing.TB, m *Model, mem *memory, sq *nicObject, link *allocationForwardLink, count int) {
	tb.Helper()
	mem.writes = mem.writes[:0]
	binary.BigEndian.PutUint32(mem.data[0x30000:], m.cqs[1].producer&0xffff)
	postReuseSend(mem, sq)
	consumer, producer, sent := sq.consumer, m.cqs[1].producer, link.sent
	completed, err := m.transmit(1, sq)
	if err != nil || !completed || sq.consumer != consumer+1 || m.cqs[1].producer != producer+1 || link.sent != sent+count || sq.pending != nil {
		tb.Fatalf("transmit: completed=%t error=%v sent=%d want=%d", completed, err, link.sent-sent, count)
	}
}

func TestTransmitReusesSQStorage(t *testing.T) {
	for _, tc := range []struct{ size, mss int }{{1500, 0}, {9000, 0}, {64054, 1448}, {64054, 8948}} {
		t.Run(fmt.Sprintf("size%d/mss%d", tc.size, tc.mss), func(t *testing.T) {
			m, mem, sq, link := sendReuseFixture(t, tc.size, tc.mss)
			count := 1
			if tc.mss != 0 {
				count = (tc.size - 54 + tc.mss - 1) / tc.mss
			}
			// Cover both SQ and CQ low-16 counter rollover after warming.
			sq.consumer, m.cqs[1].producer = 65530, 65530
			sendReuseCycle(t, m, mem, sq, link, count)
			if n := testing.AllocsPerRun(100, func() { sendReuseCycle(t, m, mem, sq, link, count) }); n != 0 {
				t.Fatalf("warmed transmit: %g allocations", n)
			}
		})
	}
}

func BenchmarkDatapathTransmit(b *testing.B) {
	for _, tc := range []struct{ size, mss int }{{1500, 0}, {9000, 0}, {64054, 1448}, {64054, 8948}} {
		b.Run(fmt.Sprintf("size%d/mss%d", tc.size, tc.mss), func(b *testing.B) {
			m, mem, sq, link := sendReuseFixture(b, tc.size, tc.mss)
			count := 1
			if tc.mss != 0 {
				count = (tc.size - 54 + tc.mss - 1) / tc.mss
			}
			sendReuseCycle(b, m, mem, sq, link, count)
			b.ReportAllocs()
			b.SetBytes(int64(tc.size))
			b.ResetTimer()
			for range b.N {
				sendReuseCycle(b, m, mem, sq, link, count)
			}
		})
	}
}

type partialSendLink struct {
	testLink
	limit int
}

func (l *partialSendLink) TryTransmit(frame []byte) bool {
	if len(l.tx) == l.limit {
		return false
	}
	return l.testLink.TryTransmit(frame)
}

func TestTSOPartialSendRetainsSQStorage(t *testing.T) {
	m, mem, sq, _ := sendReuseFixture(t, 64054, 8948)
	link := &partialSendLink{limit: 2}
	m.SetPacketLink(link)
	want, ok := segmentTCP(bytes.Clone(mem.data[0x60000:0x60000+64054]), 8948)
	if !ok {
		t.Fatal("invalid fixture")
	}
	postReuseSend(mem, sq)
	completed, err := m.transmit(1, sq)
	if err != nil || completed || sq.sent != 2 || len(sq.pending) != len(want) || m.cqs[1].producer != 0 {
		t.Fatalf("partial send: complete=%t sent=%d error=%v", completed, sq.sent, err)
	}
	// A different SQ may assemble a batch while this SQ is blocked. Neither
	// that batch nor subsequent changes in guest memory may change pending TX.
	other := &nicObject{}
	otherFrame := allocationTCPFrame(9054)
	if _, ok := other.segmentTCP(otherFrame, 1448); !ok {
		t.Fatal("other SQ segmentation failed")
	}
	clear(mem.data[0x60000 : 0x60000+64054])
	for range 3 {
		if done, err := m.transmit(1, sq); err != nil || done || sq.sent != 2 {
			t.Fatalf("blocked retry: done=%t sent=%d error=%v", done, sq.sent, err)
		}
	}
	for i, segment := range sq.pending {
		if !bytes.Equal(segment, want[i]) || cap(segment) != len(segment) {
			t.Fatalf("pending segment %d changed or overlaps the next segment", i)
		}
	}
	link.limit = len(want)
	if done, err := m.transmit(1, sq); err != nil || !done || sq.pending != nil || m.cqs[1].producer != 1 {
		t.Fatalf("resume: done=%t error=%v", done, err)
	}
	for i, segment := range link.tx {
		if !bytes.Equal(segment, want[i]) {
			t.Fatalf("delivered segment %d changed", i)
		}
	}
	// Reuse the same SQ for a new packet, preserving the downstream copies.
	copy(mem.data[0x60000:], allocationTCPFrame(64054))
	mem.data[0x60000+54] ^= 0xff
	postReuseSend(mem, sq)
	link.limit *= 2
	if done, err := m.transmit(1, sq); err != nil || !done {
		t.Fatalf("next packet: done=%t error=%v", done, err)
	}
	for i := range want {
		if !bytes.Equal(link.tx[i], want[i]) {
			t.Fatalf("SQ reuse changed previously accepted segment %d", i)
		}
	}
}

func TestSQSegmentStorageGrowthAndReuse(t *testing.T) {
	sq := &nicObject{}
	for _, size := range []int{1500, 9000, 64054, 54, 1500, 64054} {
		frame := allocationTCPFrame(size)
		for _, mss := range []int{1448, 8948} {
			segments, ok := sq.segmentTCP(frame, mss)
			if !ok {
				t.Fatalf("size=%d mss=%d failed", size, mss)
			}
			var payload []byte
			for i, segment := range segments {
				if cap(segment) != len(segment) || checksum(segment[14:34], 0) != 0 || binary.BigEndian.Uint32(segment[38:]) != uint32(i*mss) {
					t.Fatalf("invalid segment %d at size=%d mss=%d", i, size, mss)
				}
				sum := uint32(len(segment)-34) + 6 + uint32(^checksum(segment[26:34], 0))
				if checksum(segment[34:], sum) != 0 {
					t.Fatalf("invalid TCP checksum in segment %d", i)
				}
				payload = append(payload, segment[54:]...)
			}
			if !bytes.Equal(payload, frame[54:]) {
				t.Fatal("segmentation changed payload")
			}
		}
	}
}

func TestSQResetDiscardsPendingTSOBatch(t *testing.T) {
	m, mem, sq, _ := sendReuseFixture(t, 64054, 8948)
	m.objects[resourceKey{0x904, 1}] = sq
	link := &partialSendLink{limit: 2}
	m.SetPacketLink(link)
	postReuseSend(mem, sq)
	if done, err := m.transmit(1, sq); err != nil || done || sq.sent != 2 {
		t.Fatalf("partial send: done=%t error=%v", done, err)
	}
	input, output := make([]byte, 272), make([]byte, 16)
	input[8], input[11] = 0x10, 1 // READY -> RESET, SQ 1.
	m.objectCommand(0x905, input, output)
	if output[0] != 0 || sq.pending != nil || sq.pendingTX != nil || sq.sent != 0 || sq.consumer != 0 {
		t.Fatal("SQ reset retained a pending TSO batch")
	}
	input[8] = 0
	set(input[32:], "sqc", "state", 1)
	m.objectCommand(0x905, input, output)
	if output[0] != 0 {
		t.Fatal("SQ did not return to READY")
	}
	frame := allocationTCPFrame(64054)
	frame[54] ^= 0xff
	copy(mem.data[0x60000:], frame)
	want, ok := segmentTCP(frame, 8948)
	if !ok {
		t.Fatal("invalid fixture")
	}
	link.limit = 2 + len(want)
	postReuseSend(mem, sq)
	if done, err := m.transmit(1, sq); err != nil || !done || m.cqs[1].producer != 1 || len(link.tx) != link.limit {
		t.Fatalf("send after reset: done=%t error=%v", done, err)
	}
	for i := range want {
		if !bytes.Equal(link.tx[i+2], want[i]) {
			t.Fatalf("send after reset retained stale segment %d", i)
		}
	}
}

func TestSQSendDMAFailureDoesNotPublishBatch(t *testing.T) {
	m, mem, sq, link := sendReuseFixture(t, 64054, 8948)
	sendReuseCycle(t, m, mem, sq, link, 8)
	binary.BigEndian.PutUint32(mem.data[0x30000:], m.cqs[1].producer)
	postReuseSend(mem, sq)
	mem.failRead = 0x60000
	consumer, producer, sent := sq.consumer, m.cqs[1].producer, link.sent
	if done, err := m.transmit(1, sq); err == nil || done || sq.pending != nil || sq.consumer != consumer || m.cqs[1].producer != producer || link.sent != sent {
		t.Fatalf("failed DMA published pending data: done=%t error=%v", done, err)
	}
	mem.failRead = ^uint64(0)
	sendReuseCycle(t, m, mem, sq, link, 8)
}
