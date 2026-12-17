// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"encoding/binary"
	"sync"
	"testing"
)

func TestBitSetAndShiftAdd(t *testing.T) {
	for _, index := range []uint32{0, 31, 32, 63} {
		for _, input := range []uint64{0, 0x123456789abcdef0, ^uint64(0)} {
			for _, immediate := range []bool{false, true} {
				s := space(t, 4, 1)
				ins := uint32(20<<25 | 2<<20 | 1<<15 | 1<<12 | 3<<7 | 0x33)
				if immediate {
					ins = 10<<26 | index<<20 | 1<<15 | 1<<12 | 3<<7 | 0x13
				}
				var code [4]byte
				binary.LittleEndian.PutUint32(code[:], ins)
				if err := s.Map(0, 4, Executable, code[:]); err != nil {
					t.Fatal(err)
				}
				state := Thread{}
				state.X[1] = input
				state.X[2] = uint64(index) + 64
				if err := state.step(s); err != nil {
					t.Fatal(err)
				}
				if want := input | (uint64(1) << index); state.X[3] != want {
					t.Fatalf("bit %d got %x want %x", index, state.X[3], want)
				}
			}
		}
	}
	for shift := uint32(1); shift <= 3; shift++ {
		for _, op := range []uint32{0x33, 0x3b} {
			s := space(t, 4, 1)
			var code [4]byte
			binary.LittleEndian.PutUint32(code[:], 16<<25|2<<20|1<<15|(shift*2)<<12|3<<7|op)
			if err := s.Map(0, 4, Executable, code[:]); err != nil {
				t.Fatal(err)
			}
			state := Thread{}
			state.X[1] = 0xdeadbeefffffffff
			state.X[2] = 17
			a := state.X[1]
			if op == 0x3b {
				a = uint64(uint32(a))
			}
			if err := state.step(s); err != nil {
				t.Fatal(err)
			}
			if state.X[3] != (a<<shift)+17 {
				t.Fatal(state)
			}
		}
	}
}

func TestAtomicSwap(t *testing.T) {
	s := space(t, 16, 2)
	if err := s.Map(0, 8, Readable|Writable, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.Map(8, 8, Readable, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.swap(0, 4, 0x80000001); err != nil {
		t.Fatal(err)
	}
	if old, err := s.swap(0, 4, 0); err != nil || old != 0xffffffff80000001 {
		t.Fatal(old, err)
	}
	for _, addr := range []uint64{1, 8, 16} {
		if _, err := s.swap(addr, 8, 1); err == nil {
			t.Fatal("accepted invalid swap", addr)
		}
	}
	// Each concurrent exchange must return a distinct predecessor in the single
	// modification order; include the final value to account for every writer.
	var wg sync.WaitGroup
	results := make(chan uint64, 101)
	for i := uint64(1); i <= 100; i++ {
		wg.Add(1)
		go func(v uint64) {
			defer wg.Done()
			old, err := s.swap(0, 8, v)
			if err != nil {
				t.Error(err)
				return
			}
			results <- old
		}(i)
	}
	wg.Wait()
	var data [8]byte
	if err := s.Read(0, data[:]); err != nil {
		t.Fatal(err)
	}
	results <- binary.LittleEndian.Uint64(data[:])
	close(results)
	seen := map[uint64]bool{}
	for v := range results {
		if seen[v] {
			t.Fatal("duplicate predecessor", v)
		}
		seen[v] = true
	}
	if len(seen) != 101 {
		t.Fatal(len(seen))
	}
}

func TestPCCBitOperations(t *testing.T) {
	cases := []struct {
		ins        uint32
		a, b, want uint64
	}{
		{4<<25 | 4<<12 | 0x3b, 0x123456789abc8001, 0, 0x8001},
		{4<<25 | 0x3b, 0xffffffff80000000, 0x100000000, 0x180000000},
		{5<<25 | 4<<12 | 0x33, ^uint64(0), 1, ^uint64(0)},
		{5<<25 | 5<<12 | 0x33, ^uint64(0), 1, 1},
		{5<<25 | 6<<12 | 0x33, ^uint64(0), 1, 1},
		{5<<25 | 7<<12 | 0x33, ^uint64(0), 1, ^uint64(0)},
		{32<<25 | 4<<12 | 0x33, 0xf0, 0x0f, ^uint64(0xff)},
		{32<<25 | 6<<12 | 0x33, 0xf0, 0xff, ^uint64(0x0f)},
		{32<<25 | 7<<12 | 0x33, 0xff, 0xf0, 0x0f},
	}
	for _, c := range cases {
		s := space(t, 4, 1)
		var code [4]byte
		ins := c.ins | 1<<15 | 3<<7
		if c.ins != 4<<25|4<<12|0x3b {
			ins |= 2 << 20
		}
		binary.LittleEndian.PutUint32(code[:], ins)
		if err := s.Map(0, 4, Executable, code[:]); err != nil {
			t.Fatal(err)
		}
		state := Thread{}
		state.X[1] = c.a
		state.X[2] = c.b
		if err := state.step(s); err != nil {
			t.Fatal(err)
		}
		if state.X[3] != c.want {
			t.Fatalf("%x: got%x want%x", ins, state.X[3], c.want)
		}
	}
	for i := uint32(0); i < 64; i++ {
		for _, a := range []uint64{0, 0x87654321fedcba98, ^uint64(0)} {
			s := space(t, 4, 1)
			var code [4]byte
			binary.LittleEndian.PutUint32(code[:], 18<<26|i<<20|1<<15|5<<12|3<<7|0x13)
			if err := s.Map(0, 4, Executable, code[:]); err != nil {
				t.Fatal(err)
			}
			state := Thread{}
			state.X[1] = a
			if err := state.step(s); err != nil {
				t.Fatal(err)
			}
			if state.X[3] != (a>>i)&1 {
				t.Fatal(i, state)
			}
		}
	}
}

func TestPublicRuntimeByteReversal(t *testing.T) {
	// Legacy GREVIW immediate 8 swaps bytes within each halfword; 24
	// reverses the word. Upper input bits must not survive sign extension.
	for _, c := range []struct {
		imm         uint32
		input, want uint64
	}{
		{8, 0xabcdef0181234567, 0x23816745},
		{24, 0xabcdef0181234567, 0x67452381},
		{24, 0x12345678, 0x78563412},
		{24, 0x12345680, 0xffffffff80563412},
		{0, 0x1234567880000000, 0xffffffff80000000},
		{31, 1, 0xffffffff80000000},
	} {
		s := space(t, 4, 1)
		var code [4]byte
		binary.LittleEndian.PutUint32(code[:], 52<<25|c.imm<<20|1<<15|5<<12|3<<7|0x1b)
		if err := s.Map(0, 4, Executable, code[:]); err != nil {
			t.Fatal(err)
		}
		state := Thread{}
		state.X[1] = c.input
		if err := state.step(s); err != nil {
			t.Fatal(err)
		}
		if state.X[3] != c.want {
			t.Fatalf("greviw %d input%x got%x want%x", c.imm, c.input, state.X[3], c.want)
		}
	}
	s := space(t, 4, 1)
	var code [4]byte
	binary.LittleEndian.PutUint32(code[:], 0x6b8<<20|1<<15|5<<12|3<<7|0x13)
	if err := s.Map(0, 4, Executable, code[:]); err != nil {
		t.Fatal(err)
	}
	state := Thread{}
	state.X[1] = 0x0123456789abcdef
	if err := state.step(s); err != nil {
		t.Fatal(err)
	}
	if state.X[3] != 0xefcdab8967452301 {
		t.Fatal(state)
	}
}

func TestPCCCommandBitInstructions(t *testing.T) {
	for _, c := range []struct {
		name       string
		ins        uint32
		a, b, want uint64
	}{
		{"rev8.w preserves lanes", 26<<26 | 24<<20 | 1<<15 | 5<<12 | 3<<7 | 0x13, 0x0123456789abcdef, 0, 0x67452301efcdab89},
		{"grevi full reversal", 26<<26 | 63<<20 | 1<<15 | 5<<12 | 3<<7 | 0x13, 1, 0, 1 << 63},
		{"grevi identity", 26<<26 | 1<<15 | 5<<12 | 3<<7 | 0x13, 0x89abcdef01234567, 0, 0x89abcdef01234567},
		{"slli.uw zero extends", 2<<26 | 1<<15 | 1<<12 | 3<<7 | 0x1b, 0xffffffff80000000, 0, 0x80000000},
		{"slli.uw high shift", 2<<26 | 63<<20 | 1<<15 | 1<<12 | 3<<7 | 0x1b, 0xffffffff00000001, 0, 1 << 63},
		{"bclri high bit", 18<<26 | 63<<20 | 1<<15 | 1<<12 | 3<<7 | 0x13, ^uint64(0), 0, 1<<63 - 1},
		{"bext index wraps", 36<<25 | 2<<20 | 1<<15 | 5<<12 | 3<<7 | 0x33, 1 << 63, 127, 1},
		{"bext zero", 36<<25 | 2<<20 | 1<<15 | 5<<12 | 3<<7 | 0x33, 1 << 63, 64, 0},
		{"packw sign extends", 4<<25 | 2<<20 | 1<<15 | 4<<12 | 3<<7 | 0x3b, 0xdeadbeef12345678, 0x12348000, 0xffffffff80005678},
		{"packw truncates", 4<<25 | 2<<20 | 1<<15 | 4<<12 | 3<<7 | 0x3b, 0xdeadbeef12345678, 0xdeadbeef00001234, 0x12345678},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := space(t, 4, 1)
			var code [4]byte
			binary.LittleEndian.PutUint32(code[:], c.ins)
			if err := s.Map(0, 4, Executable, code[:]); err != nil {
				t.Fatal(err)
			}
			state := Thread{}
			state.X[1], state.X[2] = c.a, c.b
			if err := state.step(s); err != nil {
				t.Fatal(err)
			}
			if state.X[3] != c.want {
				t.Fatalf("got %#x want %#x", state.X[3], c.want)
			}
		})
	}
}

func TestAtomicLogicalInstructions(t *testing.T) {
	for _, width := range []uint32{2, 3} {
		for _, operation := range []uint32{0, 8, 12} {
			for ordering := uint32(0); ordering < 4; ordering++ {
				s := space(t, 16, 2)
				var code [4]byte
				binary.LittleEndian.PutUint32(code[:], operation<<27|ordering<<25|2<<20|1<<15|width<<12|3<<7|0x2f)
				if err := s.Map(0, 4, Executable, code[:]); err != nil {
					t.Fatal(err)
				}
				initial := uint64(0x8000000080000001)
				var data [8]byte
				binary.LittleEndian.PutUint64(data[:], initial)
				if err := s.Map(8, 8, Readable|Writable, data[:]); err != nil {
					t.Fatal(err)
				}
				state := Thread{}
				state.X[1] = 8
				state.X[2] = 0x4000000040000001
				if err := state.step(s); err != nil {
					t.Fatal(err)
				}
				wantOld := initial
				want := initial | state.X[2]
				if operation == 0 {
					want = initial + state.X[2]
				}
				if operation == 12 {
					want = initial & state.X[2]
				}
				if width == 2 {
					wantOld = word(initial)
					want = initial&0xffffffff00000000 | uint64(uint32(want))
				}
				if err := s.Read(8, data[:]); err != nil {
					t.Fatal(err)
				}
				if state.X[3] != wantOld || binary.LittleEndian.Uint64(data[:]) != want {
					t.Fatal(width, operation, ordering, state.X[3], data)
				}
			}
		}
	}
	// Concurrent bit setters must not lose any update.
	s := space(t, 8, 1)
	if err := s.Map(0, 8, Readable|Writable, nil); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for bit := uint(0); bit < 64; bit++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := s.atomic(0, 8, 1<<bit, 8); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	var data [8]byte
	if err := s.Read(0, data[:]); err != nil {
		t.Fatal(err)
	}
	if binary.LittleEndian.Uint64(data[:]) != ^uint64(0) {
		t.Fatal("lost concurrent update")
	}
	for _, addr := range []uint64{1, 8} {
		if _, err := s.atomic(addr, 8, 0, 12); err == nil {
			t.Fatal("invalid atomic address accepted")
		}
	}
}

func TestAtomicAddConcurrentAndWrap(t *testing.T) {
	s := space(t, 8, 1)
	data := make([]byte, 8)
	binary.LittleEndian.PutUint64(data, ^uint64(0)-31)
	if err := s.Map(0, 8, Readable|Writable, data); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 64; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := s.atomic(0, 8, 1, 0); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if err := s.Read(0, data); err != nil {
		t.Fatal(err)
	}
	if binary.LittleEndian.Uint64(data) != 32 {
		t.Fatal("lost addition or wrap", data)
	}
	binary.LittleEndian.PutUint64(data, 0x12345678ffffffff)
	if err := s.Write(0, data); err != nil {
		t.Fatal(err)
	}
	if old, err := s.atomic(0, 4, 1, 0); err != nil || old != ^uint64(0) {
		t.Fatal(old, err)
	}
	if err := s.Read(0, data); err != nil {
		t.Fatal(err)
	}
	if binary.LittleEndian.Uint64(data) != 0x1234567800000000 {
		t.Fatal("word carry escaped width", data)
	}
}

func TestRotateRegistersWidthAndMask(t *testing.T) {
	for _, tc := range []struct {
		op, f3     uint32
		a, b, want uint64
	}{
		{0x3b, 1, 0x1234567840000001, 33, 0xffffffff80000002},
		{0x3b, 5, 0x1234567800000001, 33, 0xffffffff80000000},
		{0x3b, 1, 0x1234567880000001, 32, 0xffffffff80000001},
		{0x33, 1, 0x8000000000000001, 65, 3},
		{0x33, 5, 3, 65, 0x8000000000000001},
		{0x33, 1, 0x8000000000000001, 64, 0x8000000000000001},
	} {
		s := space(t, 4, 1)
		var code [4]byte
		binary.LittleEndian.PutUint32(code[:], 48<<25|2<<20|1<<15|tc.f3<<12|3<<7|tc.op)
		if err := s.Map(0, 4, Executable, code[:]); err != nil {
			t.Fatal(err)
		}
		state := Thread{}
		state.X[1], state.X[2] = tc.a, tc.b
		if err := state.step(s); err != nil || state.X[3] != tc.want {
			t.Fatalf("%+v got=%x err=%v", tc, state.X[3], err)
		}
	}
}
