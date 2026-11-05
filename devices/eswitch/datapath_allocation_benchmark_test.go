// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package eswitch

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"testing"
)

// These benchmarks reproduce the allocation sites seen in the tenant profiles.
// Fixtures, guest memory, WQEs and pattern operands are built before timing.
func allocationTCPFrame(size int) []byte {
	frame := make([]byte, size)
	binary.BigEndian.PutUint16(frame[12:], 0x0800)
	frame[14], frame[22], frame[23] = 0x45, 64, 6
	binary.BigEndian.PutUint16(frame[16:], uint16(size-14))
	copy(frame[26:34], []byte{192, 0, 2, 1, 198, 51, 100, 2})
	frame[46], frame[47] = 0x50, 0x19
	for i := 54; i < size; i++ {
		frame[i] = byte(i)
	}
	checksumPacket(frame, 0xc0)
	return frame
}

func BenchmarkDatapathSendFrames(b *testing.B) {
	for _, size := range []int{1500, 9000} {
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			mem := &memory{data: make([]byte, 1<<20), failRead: ^uint64(0), failWrite: ^uint64(0)}
			m, err := New(mem)
			if err != nil {
				b.Fatal(err)
			}
			key := make([]byte, 64)
			for name, value := range map[string]uint64{"pd": 1, "qpn": 0xffffff, "lr": 1, "lw": 1, "length64": 1, "mkey_7_0": 0x44} {
				set(key, "mkc", name, value)
			}
			m.mkeys[1] = key
			sq := &nicObject{context: make([]byte, 256)}
			set(sq.context[48:], "wq", "pd", 1)
			frame := allocationTCPFrame(size)
			copy(mem.data[0x60000:], frame)
			wqe := make([]byte, 48)
			wqe[3] = 0x0a
			binary.BigEndian.PutUint32(wqe[32:], uint32(size))
			binary.BigEndian.PutUint32(wqe[36:], 0x144)
			binary.BigEndian.PutUint64(wqe[40:], 0x60000)
			frames, ok, err := m.sendFrames(sq, wqe)
			if err != nil || !ok || len(frames) != 1 || !bytes.Equal(frames[0], frame) {
				b.Fatalf("send fixture: valid=%t error=%v", ok, err)
			}
			b.ReportAllocs()
			b.SetBytes(int64(size))
			b.ResetTimer()
			for range b.N {
				if _, ok, err := m.sendFrames(sq, wqe); err != nil || !ok {
					b.Fatalf("send: valid=%t error=%v", ok, err)
				}
			}
		})
	}
}

func BenchmarkDatapathSegmentTCP(b *testing.B) {
	for _, mss := range []int{1448, 8948} {
		b.Run(fmt.Sprintf("payload64000/mss%d", mss), func(b *testing.B) {
			frame := allocationTCPFrame(64000 + 54)
			sq := &nicObject{}
			segments, ok := sq.segmentTCP(frame, mss)
			if !ok || len(segments) != (64000+mss-1)/mss {
				b.Fatal("segmentation fixture failed")
			}
			var payload []byte
			for _, segment := range segments {
				payload = append(payload, segment[54:]...)
			}
			if !bytes.Equal(payload, frame[54:]) {
				b.Fatal("segmentation changed payload")
			}
			b.ReportAllocs()
			b.SetBytes(64000)
			b.ResetTimer()
			for range b.N {
				if _, ok := sq.segmentTCP(frame, mss); !ok {
					b.Fatal("segmentation failed")
				}
			}
		})
	}
}

func BenchmarkDatapathApplyPattern(b *testing.B) {
	// The address rewrite and metadata-save pattern used by the existing
	// queued-pattern correctness tests. Zero arguments rewrite both addresses.
	raw, err := hex.DecodeString("30150000005600003016000000530000311d0010005500006000000000000000304a0008005510006000000000000000300600060055180060000000000000003073000200551e0010150000000000001016000000000000")
	if err != nil {
		b.Fatal(err)
	}
	ops := make([][8]byte, len(raw)/8)
	for i := range ops {
		copy(ops[i][:], raw[i*8:])
	}
	edit := &patternEdit{pattern: &hwsLeaf{pattern: ops}, argument: &hwsLeaf{argData: make([]byte, 128)}}
	for _, size := range []int{1500, 9000} {
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			frame := allocationTCPFrame(size)
			original := bytes.Clone(frame)
			p := flowPacket{frame: frame}
			match := packetMatch(frame)
			if p.applyPattern(edit, &match) != nil || !allZero(p.frame[26:34]) || !bytes.Equal(frame, original) {
				b.Fatal("rewrite fixture failed or changed borrowed input")
			}
			initialMatch := packetMatch(frame)
			b.ReportAllocs()
			b.SetBytes(int64(size))
			b.ResetTimer()
			for range b.N {
				// Each operation starts with a fresh borrowed packet, as in
				// forwarding; reuse of an already rewritten packet hides copies.
				p := flowPacket{frame: frame}
				match := initialMatch
				if p.applyPattern(edit, &match) != nil {
					b.Fatal("rewrite failed")
				}
			}
		})
	}
}
