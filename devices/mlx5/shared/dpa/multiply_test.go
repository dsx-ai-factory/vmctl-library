// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"math/big"
	"testing"
)

func TestMultiplyHighAgainstBigIntegers(t *testing.T) {
	values := []uint64{0, 1, 2, 0x7fffffffffffffff, 0x8000000000000000, 0xfffffffffffffffe, 0xffffffffffffffff, 0x123456789abcdef0}
	for _, a := range values {
		for _, b := range values {
			for f := uint32(1); f <= 3; f++ {
				x, y := new(big.Int).SetUint64(a), new(big.Int).SetUint64(b)
				if f != 3 {
					x.SetInt64(int64(a))
				}
				if f == 1 {
					y.SetInt64(int64(b))
				}
				x.Mul(x, y)
				x.Rsh(x, 64)
				x.And(x, new(big.Int).SetUint64(^uint64(0)))
				got, ok := multiplyDivide(f, a, b, false)
				if !ok || got != x.Uint64() {
					t.Fatalf("f%d %#x %#x: got%#x want%#x", f, a, b, got, x.Uint64())
				}
			}
		}
	}
}

func TestDivisionArchitecturalEdges(t *testing.T) {
	for _, narrow := range []bool{false, true} {
		min := uint64(1) << 63
		if narrow {
			min = 1 << 31
		}
		for _, c := range []struct {
			f          uint32
			a, b, want uint64
		}{
			{4, min, ^uint64(0), wordOrFull(min, narrow)},
			{6, min, ^uint64(0), 0},
			{4, 7, 0, ^uint64(0)}, {5, 7, 0, ^uint64(0)},
			{6, 0xfffffffffffffff9, 0, 0xfffffffffffffff9},
			{7, 0xfffffffffffffff9, 0, 0xfffffffffffffff9},
			{4, 0xfffffffffffffff9, 2, 0xfffffffffffffffd},
			{6, 0xfffffffffffffff9, 2, ^uint64(0)},
		} {
			got, ok := multiplyDivide(c.f, c.a, c.b, narrow)
			if !ok || got != c.want {
				t.Fatalf("narrow%v case%+v got%#x", narrow, c, got)
			}
		}
	}
}
func wordOrFull(v uint64, narrow bool) uint64 {
	if narrow {
		return word(v)
	}
	return v
}
