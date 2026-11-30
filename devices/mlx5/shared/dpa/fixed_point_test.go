// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"encoding/binary"
	"math/big"
	"testing"
)

func TestReciprocalQ16(t *testing.T) {
	for _, x := range []int32{3, 65536, 131072, 196608, 0x3fff000, 2147483647, -2, -3, -65536, -196608, -2147483648} {
		want := new(big.Int).Quo(new(big.Int).Lsh(big.NewInt(1), 32), big.NewInt(int64(x))).Int64()
		got, err := reciprocalQ16(uint64(int64(x)))
		if err != nil || int64(got) != want {
			t.Fatal(x, got, want, err)
		}
	}
	for _, x := range []uint64{0, 1, 2, ^uint64(0)} {
		if _, err := reciprocalQ16(x); err != ErrRange {
			t.Fatal(x, err)
		}
	}
}

func TestPCCArithmeticInstructions(t *testing.T) {
	for _, tc := range []struct {
		ins        uint32
		a, b, want uint64
	}{
		{0x6000919b, 0, 0, 32},
		{0x6000919b, 0xffffffff00000001, 0, 31},
		{0x6000919b, 0x80000000, 0, 0},
		{0x282091bb, 0, 63, 0xffffffff80000000},
		{0x282091bb, 0xffffffff00000000, 32, 1},
		{0x0600818b, 0x3fff000, 0, 64},
	} {
		s := space(t, 4, 1)
		var code [4]byte
		binary.LittleEndian.PutUint32(code[:], tc.ins)
		if err := s.Map(0, 4, Executable, code[:]); err != nil {
			t.Fatal(err)
		}
		state := Thread{}
		state.X[1], state.X[2] = tc.a, tc.b
		if err := state.step(s); err != nil || state.X[3] != tc.want {
			t.Fatalf("%#x got %#x want %#x: %v", tc.ins, state.X[3], tc.want, err)
		}
	}
}
