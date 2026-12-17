// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package subfunction

import (
	"encoding/binary"
	"testing"
)

func TestLifecycleAndLatchedEvents(t *testing.T) {
	s := State{Armed: true}
	for _, step := range []struct {
		driver, enable bool
		want           byte
	}{{false, true, Active}, {true, true, InUse}, {false, false, Teardown}, {true, false, Allocated}} {
		if s.Value == Invalid {
			s.Set(Allocated)
		}
		var next, status byte
		if step.driver {
			next, status = s.Driver(step.enable)
		} else {
			next, status = s.Control(step.enable)
		}
		if status != 0 || next != step.want {
			t.Fatalf("state %d: next=%d status=%d", s.Value, next, status)
		}
		s.Set(next)
	}
	data, pending := s.Event(0x8001)
	if !pending || binary.BigEndian.Uint16(data[2:]) != 0x8001 {
		t.Fatal("lost transition")
	}
	// Failed event publication is represented by withholding acknowledgement.
	if _, pending = s.Event(0x8001); !pending {
		t.Fatal("failed publication consumed event")
	}
	s.AckEvent()
	if _, pending = s.Event(0x8001); pending {
		t.Fatal("duplicate event")
	}
	s.WriteQuery(make([]byte, 32))
	s.Set(Active)
	if status := s.ApplyModify(Request{Fields: 1, Armed: true}, false); status != 0 {
		t.Fatal(status)
	}
	if _, pending = s.Event(0x8001); !pending {
		t.Fatal("lost query/rearm race")
	}
}
func TestMalformedModifyIsAtomic(t *testing.T) {
	valid := make([]byte, 32)
	binary.BigEndian.PutUint16(valid[10:], 0x8000)
	valid[15], valid[16] = 3, 0x80
	binary.BigEndian.PutUint32(valid[20:], 17)
	for _, offset := range []int{2, 4, 6, 8, 14, 17, 24, 31} {
		in := append([]byte(nil), valid...)
		in[offset] |= 0x40
		if _, status := Decode(Modify, in, 16); status != 3 {
			t.Fatalf("offset %d: %d", offset, status)
		}
	}
	r, status := Decode(Modify, valid, 16)
	if status != 0 {
		t.Fatal(status)
	}
	for _, state := range []byte{Invalid, Active, InUse, Teardown} {
		s := State{Value: state}
		before := s
		if s.ApplyModify(r, false) != 4 || s != before {
			t.Fatal("invalid transition mutated state")
		}
	}
	s := State{Value: Allocated, Number: 9}
	before := s
	if s.ApplyModify(r, true) != 3 || s != before {
		t.Fatal("duplicate number partially armed slot")
	}
	if s.ApplyModify(r, false) != 0 || s.Number != 17 || !s.Armed {
		t.Fatal("valid modify failed")
	}
}
func TestApertureAndWireBounds(t *testing.T) {
	for _, op := range []uint16{Alloc, Dealloc, Query, Modify} {
		size, out := 16, 16
		if op == Modify {
			size = 32
		}
		if op == Query {
			out = 32
		}
		for _, n := range []int{0, size - 1, size + 1} {
			if _, status := Decode(op, make([]byte, n), out); status != 0x50 {
				t.Fatalf("op%x size%d status%d", op, n, status)
			}
		}
		if _, status := Decode(op, make([]byte, size), out-1); status != 0x51 {
			t.Fatal("short output accepted")
		}
	}
	for _, f := range []uint16{0, 0x7fff, 0x803f, 0xffff} {
		if _, ok := Index(f, 0x8000, 63); ok {
			t.Fatal("padding or underflow slot accepted")
		}
	}
	if i, ok := Index(0x803e, 0x8000, 63); !ok || i != 62 {
		t.Fatal("last slot rejected")
	}
}
