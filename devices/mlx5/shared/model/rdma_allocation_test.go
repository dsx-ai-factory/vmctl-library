// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/roce"
	"testing"
)

func TestRDMASendAllocationAndOwnership(t *testing.T) {
	for _, size := range []int{0, 1, 256, 4097, 65536} {
		for _, mtu := range []uint64{1, 3, 5} {
			t.Run(fmt.Sprintf("size%d/mtu%d", size, mtu), func(t *testing.T) {
				m, mem, _ := packetFixture(t)
				q := &rdmaQP{state: 3, ring: dmaRing{Pages: []uint64{0x70000}, PageShift: 12, LogSize: 3, LogStride: 6}}
				qpSet(q.context[:], 0x28, 24, 1)
				qpSet(q.context[:], 0x40, 3, mtu)
				qpSet(q.context[:], 0xa8, 24, 24)
				qpSet(q.context[:], 0x500, 64, 0x30080)
				w := mem.data[0x70000:0x70030]
				w[3] = 8
				binary.BigEndian.PutUint32(w[4:], 23<<8|3)
				w[11] = 8
				binary.BigEndian.PutUint64(w[16:], 0x60000)
				binary.BigEndian.PutUint32(w[24:], 0x144)
				binary.BigEndian.PutUint32(w[32:], uint32(size))
				binary.BigEndian.PutUint32(w[36:], 0x144)
				binary.BigEndian.PutUint64(w[40:], 0x80000)
				binary.BigEndian.PutUint32(mem.data[0x30084:], 1)
				payload := mem.data[0x80000 : 0x80000+size]
				for i := range payload {
					payload[i] = byte(i*17 + 3)
				}
				prepare := func() *rdmaSend {
					s, err := m.prepareRDMA(23, q)
					if err != nil || s == nil || s.failure != 0 {
						t.Fatalf("prepare: %v %+v", err, s)
					}
					return s
				}
				first := prepare()
				chunk := 1 << (mtu + 7)
				if len(first.frames) != max(1, (size+chunk-1)/chunk) {
					t.Fatal("segment count")
				}
				var assembled []byte
				saved := make([][]byte, len(first.frames))
				for i, frame := range first.frames {
					packet, err := roce.Decode(frame)
					if err != nil {
						t.Fatal(err)
					}
					assembled = append(assembled, packet.Payload...)
					saved[i] = bytes.Clone(frame)
					if cap(frame) != len(frame) {
						t.Fatal("frame can overwrite following segment")
					}
				}
				if !bytes.Equal(assembled, payload) {
					t.Fatal("segmented payload differs from DMA source")
				}
				// Later WQEs and guest source changes must not alter bytes held for retries.
				for i := range payload {
					payload[i] ^= 0xff
				}
				second := prepare()
				if size != 0 && bytes.Equal(first.frames[0], second.frames[0]) {
					t.Fatal("second send did not change")
				}
				for i := range saved {
					if !bytes.Equal(first.frames[i], saved[i]) {
						t.Fatal("in-flight retry frame overwritten")
					}
				}
				if n := testing.AllocsPerRun(100, func() { prepare() }); n > 8 {
					t.Fatalf("%g allocations for %d-byte write; must not scale with packet count", n, size)
				}
			})
		}
	}
}
