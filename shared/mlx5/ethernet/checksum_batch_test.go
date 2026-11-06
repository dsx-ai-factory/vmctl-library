// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package ethernet

import (
	"encoding/binary"
	"fmt"
	"math/rand"
	"testing"
)

func checksumReference(data []byte, initial uint32) uint16 {
	sum := uint64(initial)
	for i, b := range data {
		if i&1 == 0 {
			sum += uint64(b) << 8
		} else {
			sum += uint64(b)
		}
	}
	for sum>>16 != 0 {
		sum = (sum & 65535) + (sum >> 16)
	}
	return ^uint16(sum)
}

func TestChecksumBatches(t *testing.T) {
	data := make([]byte, 262145)
	rand.New(rand.NewSource(36)).Read(data)
	for _, n := range []int{0, 1, 2, 3, 15, 16, 17, 31, 32, 33, 63, 64, 65, 1500, 9000, 65535, 65575, 131073, 262144} {
		for offset := 0; offset < 2; offset++ {
			for _, seed := range []uint32{0, 1, 65535, 65536, 0xfffffff0, 0xffffffff} {
				b := data[offset : offset+n]
				if got, want := Checksum(b, seed), checksumReference(b, seed); got != want {
					t.Fatalf("length=%d offset=%d seed=%x: got %x want %x", n, offset, seed, got, want)
				}
			}
		}
	}
	for i := range data {
		data[i] = 255
	}
	for _, n := range []int{31, 32, 33, 65535, 131073, 262145} {
		if got, want := Checksum(data[:n], 0xffffffff), checksumReference(data[:n], 0xffffffff); got != want {
			t.Fatalf("all-ones length=%d: got %x want %x", n, got, want)
		}
	}
}

var checksumBenchmarkSink uint16

func BenchmarkChecksumBatch(b *testing.B) {
	for _, size := range []int{64, 1500, 9000, 65535} {
		data := make([]byte, size)
		rand.New(rand.NewSource(36)).Read(data)
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			b.SetBytes(int64(size))
			for b.Loop() {
				checksumBenchmarkSink = Checksum(data, 0)
			}
		})
	}
}

func checksumPrior(data []byte, sum uint32) uint16 {
	for len(data) >= 2 {
		sum += uint32(binary.BigEndian.Uint16(data))
		data = data[2:]
	}
	if len(data) != 0 {
		sum += uint32(data[0]) << 8
	}
	for sum>>16 != 0 {
		sum = (sum & 65535) + (sum >> 16)
	}
	return ^uint16(sum)
}
func BenchmarkChecksumPrior(b *testing.B) {
	for _, size := range []int{64, 1500, 9000, 65535} {
		data := make([]byte, size)
		rand.New(rand.NewSource(36)).Read(data)
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			b.SetBytes(int64(size))
			for b.Loop() {
				checksumBenchmarkSink = checksumPrior(data, 0)
			}
		})
	}
}
