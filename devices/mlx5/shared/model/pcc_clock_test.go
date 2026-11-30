// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"math/bits"
	"testing"
	"time"
)

func TestPCCDeviceClock(t *testing.T) {
	m, _ := newTestModel(t)
	caps := m.maximumCaps()
	if get(caps[:], "cmd_hca_cap", "device_frequency_khz") != 0 || m.Read(0x1004, 4) != 0 {
		t.Fatal("default profile advertises PCC clock")
	}
	general2 := m.general2Caps()
	if general2[0x2e]&0x80 != 0 {
		t.Fatal("disabled priority capability")
	}
	m.pccReactionPoint = true
	general2 = m.general2Caps()
	if general2[0x2e]&0x80 == 0 {
		t.Fatal("priority capability missing")
	}
	caps = m.maximumCaps()
	for _, kind := range []uint16{dpa.ProcessObject, dpa.MemoryObject, dpa.ThreadObject, dpa.OutboxObject, dpa.WindowObject} {
		if get(caps[:], "cmd_hca_cap", "general_obj_types")&(uint64(1)<<kind) == 0 {
			t.Fatal("implemented DPA object missing", kind)
		}
	}
	if get(caps[:], "cmd_hca_cap", "apu") != 1 {
		t.Fatal("DPA target discovery missing")
	}
	in, out := make([]byte, 16), make([]byte, 4112)
	m.enabled = true
	binary.BigEndian.PutUint16(in, 0x100)
	binary.BigEndian.PutUint16(in[6:], 0x49)
	if err := m.dispatch(in, out); err != nil {
		t.Fatal(err)
	}
	if uint64(binary.BigEndian.Uint32(out[20:]))<<(out[16]&31) != 32<<20 {
		t.Fatal("DUMEM heap capacity discovery mismatch")
	}
	if out[0] != 0 || out[16+0x14] != 3 || out[16+0x15] != 0 {
		t.Fatal("CX9 DPA model version missing")
	}
	if get(caps[:], "cmd_hca_cap", "device_frequency_khz") != 1000 {
		t.Fatal("clock frequency does not describe microsecond ticks")
	}
	// Exercise both halves beyond the first low-word rollover.
	m.started = time.Now().Add(-((1 << 32) + 123456) * time.Microsecond)
	before := uint64(time.Since(m.started).Microseconds())
	hi := bits.ReverseBytes32(uint32(m.Read(0x1000, 4)))
	lo := bits.ReverseBytes32(uint32(m.Read(0x1004, 4)))
	after := uint64(time.Since(m.started).Microseconds())
	ticks := uint64(hi)<<32 | uint64(lo)
	if ticks < before || ticks > after {
		t.Fatalf("internal timer %d outside clock bounds [%d,%d]", ticks, before, after)
	}
}
