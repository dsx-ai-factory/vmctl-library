// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package roce

import (
	"bytes"
	"fmt"
	"hash/crc32"
	"testing"
)

func TestICRCWithoutScratchAllocation(t *testing.T) {
	for _, size := range []int{40, 41, 44, 56, 1040, 4152} {
		for seed := uint32(1); seed <= 16; seed++ {
			state := seed
			packet := make([]byte, size)
			for i := range packet {
				state = state*1664525 + 1013904223
				packet[i] = byte(state >> 24)
			}
			original := bytes.Clone(packet)
			reference := append(bytes.Repeat([]byte{255}, 8), packet...)
			for _, i := range []int{9, 16, 18, 19, 34, 35, 40} {
				reference[i] = 255
			}
			want := crc32.ChecksumIEEE(reference)
			if got := icrc(packet); got != want {
				t.Fatalf("size %d: CRC %08x want %08x", size, got, want)
			}
			if !bytes.Equal(packet, original) {
				t.Fatal("CRC modified caller's frame")
			}
			if n := testing.AllocsPerRun(100, func() {
				if icrc(packet) != want {
					t.Fatal("CRC changed")
				}
			}); n != 0 {
				t.Fatalf("size %d: %g CRC allocations", size, n)
			}
		}
	}
}

func TestAppendEncodeReusesStorage(t *testing.T) {
	for _, opcode := range []byte{WriteOnly, WriteFirst, WriteMiddle, WriteLast, Ack, CNP, UDSendOnly} {
		for _, size := range []int{0, 1, 3, 256, 4096} {
			if opcode == CNP && size != 0 {
				continue
			}
			p := Packet{Opcode: opcode, QPN: 7, Payload: bytes.Repeat([]byte{0x5a}, size)}
			want, err := Encode(p)
			if err != nil {
				t.Fatal(err)
			}
			storage := bytes.Repeat([]byte{0xa5}, len(want)+3)
			prefix := storage[:3]
			run := func() {
				got, err := AppendEncode(prefix, p)
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(got[:3], []byte{0xa5, 0xa5, 0xa5}) || !bytes.Equal(got[3:], want) {
					t.Fatalf("reused encoding differs opcode=%d size=%d", opcode, size)
				}
				if _, err := Decode(got[3:]); err != nil {
					t.Fatal(err)
				}
			}
			run()
			if n := testing.AllocsPerRun(100, run); n != 0 {
				t.Fatalf("encode/decode: %g allocations", n)
			}
			before := bytes.Clone(storage)
			if _, err := AppendEncode(prefix, Packet{Opcode: 0xff}); err == nil {
				t.Fatal("accepted invalid opcode")
			}
			if !bytes.Equal(storage, before) {
				t.Fatal("invalid packet changed destination")
			}
		}
	}
}

// Reference the original copying algorithm so throughput changes are visible
// alongside the allocation reduction for ACKs and full data packets.
func BenchmarkICRC(b *testing.B) {
	copyCRC := func(packet []byte) uint32 {
		scratch := make([]byte, 8+len(packet))
		for i := range 8 {
			scratch[i] = 255
		}
		copy(scratch[8:], packet)
		for _, i := range []int{9, 16, 18, 19, 34, 35, 40} {
			scratch[i] = 255
		}
		return crc32.ChecksumIEEE(scratch)
	}
	for _, size := range []int{44, 1064, 4136} {
		packet := bytes.Repeat([]byte{0x5a}, size)
		for _, tc := range []struct {
			name string
			run  func([]byte) uint32
		}{{"direct", icrc}, {"copy-reference", copyCRC}} {
			b.Run(fmt.Sprintf("%s/%d", tc.name, size), func(b *testing.B) {
				b.ReportAllocs()
				b.SetBytes(int64(size))
				for b.Loop() {
					tc.run(packet)
				}
			})
		}
	}
}
