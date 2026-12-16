// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package model

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"
	"testing"

	"github.com/NVIDIA/vmctl/devices/mlx5/internal/statistics"
)

// Guest memory holding the posted receive buffers: one 0x10000-byte area per
// ring slot, one 0x4000-byte buffer per fragment.
const (
	oversizeBuffers    = 0x60000
	oversizeBuffersEnd = 0xa0000
	oversizeBufferSize = 0x4000
	oversizePattern    = 0xa5
)

func oversizeBuffer(slot, fragment int) int {
	return oversizeBuffers + slot*0x10000 + fragment*oversizeBufferSize
}

// receiveOversizeFixture posts the same WQE in all four ring slots: one data
// segment per capacity (at most four), each with its own guest buffer. Every
// buffer is pre-filled with a pattern, so any write to one is visible.
func receiveOversizeFixture(t *testing.T, capacities []int) (*Model, *memory, *nicObject, *statistics.Collection) {
	t.Helper()
	stride := uint(4)
	for 1<<stride < 16*len(capacities) {
		stride++
	}
	m, mem, rq, _ := receiveAllocationFixture(t, 60, stride)
	stats := &statistics.Collection{}
	m.SetStatistics(stats)
	clear(mem.data[0x50000:0x51000])
	for i := oversizeBuffers; i < oversizeBuffersEnd; i++ {
		mem.data[i] = oversizePattern
	}
	for slot := 0; slot < 4; slot++ {
		for fragment, capacity := range capacities {
			descriptor := mem.data[0x50000+(slot<<stride)+fragment*16:][:16]
			binary.BigEndian.PutUint32(descriptor, uint32(capacity))
			binary.BigEndian.PutUint32(descriptor[4:], 0x144)
			binary.BigEndian.PutUint64(descriptor[8:], uint64(oversizeBuffer(slot, fragment)))
		}
	}
	return m, mem, rq, stats
}

func oversizeFrame(size int, seed byte) []byte {
	frame := make([]byte, size)
	for i := range frame {
		frame[i] = byte(i%251) ^ seed
	}
	copy(frame, ethernetFrame())
	return frame
}

func oversizeTagged(frame []byte) []byte {
	tagged := make([]byte, len(frame)+4)
	copy(tagged, frame[:12])
	binary.BigEndian.PutUint16(tagged[12:], 0x8100)
	binary.BigEndian.PutUint16(tagged[14:], 0x123)
	copy(tagged[16:], frame[12:])
	return tagged
}

// oversizeReceive offers frame to the RQ with exactly one more WQE posted and
// returns the completion it produced.
func oversizeReceive(t *testing.T, m *Model, mem *memory, rq *nicObject, frame []byte) []byte {
	t.Helper()
	cq := m.cqs[1]
	before := cq.producer
	mem.writes = mem.writes[:0]
	binary.BigEndian.PutUint32(mem.data[0x30000:], before&0xffff)
	binary.BigEndian.PutUint32(mem.data[0x30004:], (rq.consumer+1)&0xffff)
	consumed, err := m.receiveMetadata(rq, frame, 0xabcdef, 0xfedcba98)
	if err != nil || !consumed || cq.producer != before+1 {
		t.Fatalf("receive consumed=%t producer=%d err=%v", consumed, cq.producer, err)
	}
	return mem.data[0x40000+int(before&3)*64:][:64]
}

// oversizeSlotHolds reports whether the slot's posted buffers hold exactly
// frame, split at the fragment capacities, with every other byte untouched.
func oversizeSlotHolds(mem *memory, slot int, capacities []int, frame []byte) bool {
	for fragment, capacity := range capacities {
		n := min(capacity, len(frame))
		buffer := mem.data[oversizeBuffer(slot, fragment):][:oversizeBufferSize]
		if !bytes.Equal(buffer[:n], frame[:n]) || !bytes.Equal(buffer[n:], bytes.Repeat([]byte{oversizePattern}, oversizeBufferSize-n)) {
			return false
		}
		frame = frame[n:]
	}
	return len(frame) == 0
}

func oversizeCounters(stats *statistics.Collection) (tooSmall, packets uint64) {
	pf := stats.Snapshot()["pf"]
	return pf["rx_buffer_too_small"], pf["rx_packets"]
}

var oversizeLayouts = [][]int{{2048}, {64, 1024, 960}}

// A frame exactly as long as the posted buffers still fits.
func TestReceiveDeliversFrameAtPostedCapacity(t *testing.T) {
	for _, capacities := range oversizeLayouts {
		t.Run(fmt.Sprintf("fragments%d", len(capacities)), func(t *testing.T) {
			m, mem, rq, stats := receiveOversizeFixture(t, capacities)
			frame := oversizeFrame(2048, 0)
			cqe := oversizeReceive(t, m, mem, rq, frame)
			if cqe[63] != 0x20 || cqe[55] != 0 || binary.BigEndian.Uint32(cqe[44:48]) != 2048 || binary.BigEndian.Uint16(cqe[60:62]) != 0 || rq.consumer != 1 {
				t.Fatalf("completion %x consumer=%d", cqe, rq.consumer)
			}
			if !oversizeSlotHolds(mem, 0, capacities, frame) {
				t.Fatal("posted buffers do not hold the frame")
			}
			if tooSmall, packets := oversizeCounters(stats); tooSmall != 0 || packets != 1 {
				t.Fatalf("rx_buffer_too_small=%d rx_packets=%d", tooSmall, packets)
			}
		})
	}
}

// A longer frame is dropped whole: no posted buffer is written, the error
// completion reports zero bytes, and the next WQE still receives normally.
func TestReceiveDropsFrameLongerThanPostedBuffers(t *testing.T) {
	for _, capacities := range oversizeLayouts {
		for _, length := range []int{2049, 9000} {
			t.Run(fmt.Sprintf("fragments%d/length%d", len(capacities), length), func(t *testing.T) {
				m, mem, rq, stats := receiveOversizeFixture(t, capacities)
				untouched := bytes.Clone(mem.data[oversizeBuffers:oversizeBuffersEnd])
				cqe := oversizeReceive(t, m, mem, rq, oversizeFrame(length, 0))
				for _, address := range mem.writes {
					if address >= oversizeBuffers && address < oversizeBuffersEnd {
						t.Fatalf("wrote guest receive buffer at %#x", address)
					}
				}
				if !bytes.Equal(mem.data[oversizeBuffers:oversizeBuffersEnd], untouched) {
					t.Fatal("posted buffers changed")
				}
				if cqe[63] != 0xe0 || cqe[55] != 1 || binary.BigEndian.Uint32(cqe[44:48]) != 0 || binary.BigEndian.Uint16(cqe[60:62]) != 0 || rq.consumer != 1 {
					t.Fatalf("completion %x consumer=%d", cqe, rq.consumer)
				}
				if tooSmall, packets := oversizeCounters(stats); tooSmall != 1 || packets != 0 {
					t.Fatalf("rx_buffer_too_small=%d rx_packets=%d", tooSmall, packets)
				}

				next := oversizeFrame(2048, 0x5a)
				cqe = oversizeReceive(t, m, mem, rq, next)
				if cqe[63] != 0x20 || binary.BigEndian.Uint32(cqe[44:48]) != 2048 || binary.BigEndian.Uint16(cqe[60:62]) != 1 || rq.consumer != 2 {
					t.Fatalf("following completion %x consumer=%d", cqe, rq.consumer)
				}
				if !oversizeSlotHolds(mem, 1, capacities, next) {
					t.Fatal("following WQE's buffers do not hold the following frame")
				}
				if !oversizeSlotHolds(mem, 0, capacities, nil) {
					t.Fatal("dropped frame's buffers changed")
				}
				if tooSmall, packets := oversizeCounters(stats); tooSmall != 1 || packets != 1 {
					t.Fatalf("after following frame: rx_buffer_too_small=%d rx_packets=%d", tooSmall, packets)
				}
			})
		}
	}
}

// The posted capacity is compared with the bytes that would be written, that
// is, after receive VLAN stripping removes the tag.
func TestReceiveOversizeAppliesAfterVLANStripping(t *testing.T) {
	capacities := []int{2048}
	m, mem, rq, stats := receiveOversizeFixture(t, capacities)
	frame := oversizeFrame(2048, 0)
	cqe := oversizeReceive(t, m, mem, rq, oversizeTagged(frame))
	if cqe[63] != 0x20 || cqe[29]&1 == 0 || binary.BigEndian.Uint32(cqe[44:48]) != 2048 || !oversizeSlotHolds(mem, 0, capacities, frame) {
		t.Fatalf("stripped frame at capacity: completion %x", cqe)
	}
	cqe = oversizeReceive(t, m, mem, rq, oversizeTagged(oversizeFrame(2049, 0)))
	if cqe[63] != 0xe0 || cqe[55] != 1 || binary.BigEndian.Uint32(cqe[44:48]) != 0 || !oversizeSlotHolds(mem, 1, capacities, nil) {
		t.Fatalf("stripped frame over capacity: completion %x", cqe)
	}
	if tooSmall, packets := oversizeCounters(stats); tooSmall != 1 || packets != 1 {
		t.Fatalf("rx_buffer_too_small=%d rx_packets=%d", tooSmall, packets)
	}
}

// A memory key rejected by the preflight fails the whole frame before any DMA:
// no posted buffer is written, not even through the valid fragment, and the
// protection error completion reports zero bytes.
func TestReceiveProtectionErrorBeforeDMAReportsZeroBytes(t *testing.T) {
	capacities := []int{1000, 1000}
	for _, invalid := range []int{1, 0} {
		t.Run(fmt.Sprintf("fragment%d", invalid), func(t *testing.T) {
			m, mem, rq, stats := receiveOversizeFixture(t, capacities)
			// Only the first ring slot names a memory key that does not exist.
			binary.BigEndian.PutUint32(mem.data[0x50000+invalid*16+4:], 0x244)
			untouched := bytes.Clone(mem.data[oversizeBuffers:oversizeBuffersEnd])
			cqe := oversizeReceive(t, m, mem, rq, oversizeFrame(1500, 0))
			for _, address := range mem.writes {
				if address >= oversizeBuffers && address < oversizeBuffersEnd {
					t.Fatalf("wrote guest receive buffer at %#x", address)
				}
			}
			if !bytes.Equal(mem.data[oversizeBuffers:oversizeBuffersEnd], untouched) {
				t.Fatal("posted buffers changed")
			}
			if cqe[63] != 0xe0 || cqe[55] != 4 || binary.BigEndian.Uint16(cqe[60:62]) != 0 || rq.consumer != 1 {
				t.Fatalf("completion %x consumer=%d", cqe, rq.consumer)
			}
			if count := binary.BigEndian.Uint32(cqe[44:48]); count != 0 {
				t.Fatalf("byte count %d, want 0", count)
			}
			pf := stats.Snapshot()["pf"]
			if pf["rx_protection_errors"] != 1 || pf["rx_buffer_too_small"] != 0 || pf["rx_packets"] != 0 {
				t.Fatalf("counters %v", pf)
			}

			next := oversizeFrame(1500, 0x5a)
			cqe = oversizeReceive(t, m, mem, rq, next)
			if cqe[63] != 0x20 || binary.BigEndian.Uint32(cqe[44:48]) != 1500 || binary.BigEndian.Uint16(cqe[60:62]) != 1 || rq.consumer != 2 {
				t.Fatalf("following completion %x consumer=%d", cqe, rq.consumer)
			}
			if !oversizeSlotHolds(mem, 1, capacities, next) || !oversizeSlotHolds(mem, 0, capacities, nil) {
				t.Fatal("following frame not delivered to the following WQE only")
			}
			pf = stats.Snapshot()["pf"]
			if pf["rx_protection_errors"] != 1 || pf["rx_packets"] != 1 {
				t.Fatalf("counters after following frame %v", pf)
			}
		})
	}
}

// The error log records the first drop on a queue, not one line per packet.
func TestReceiveOversizeTracedOncePerQueue(t *testing.T) {
	m, mem, rq, stats := receiveOversizeFixture(t, []int{2048})
	var lines []string
	m.ResourceTrace = func(format string, args ...any) { lines = append(lines, fmt.Sprintf(format, args...)) }
	for range 3 {
		oversizeReceive(t, m, mem, rq, oversizeFrame(2049, 0))
	}
	if len(lines) != 1 || !strings.Contains(lines[0], "capacity=2048 frame_length=2049") {
		t.Fatalf("trace lines: %q", lines)
	}
	if tooSmall, _ := oversizeCounters(stats); tooSmall != 3 {
		t.Fatalf("rx_buffer_too_small=%d", tooSmall)
	}
}
