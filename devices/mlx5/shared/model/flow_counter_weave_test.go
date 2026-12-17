// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"testing"
)

func TestWeaveCounterReservationAndRemainingBudget(t *testing.T) {
	t.Run("startup", func(t *testing.T) { testWeaveCounterBudget(t, 223440) })
	t.Run("runtime", func(t *testing.T) { testWeaveCounterBudget(t, 523440) })
}
func testWeaveCounterBudget(t *testing.T, requested int) {
	m, _ := sfManager(t)
	uid := steeringUID(t, m)
	var bases []uint32
	remaining := requested
	for log := byte(19); ; log-- {
		count := 1 << log
		if remaining >= count {
			in := steeringRequest(uid, 16)
			in[14] = log
			base := mustCommand(t, m, 0x939, in)
			bases = append(bases, base)
			if base%uint32(count) != 0 {
				t.Fatal("unaligned reservation")
			}
			remaining -= count
		}
		if log == 0 {
			break
		}
	}
	if remaining != 0 || len(m.flowCounters) != requested {
		t.Fatal("DOCA reservation incomplete")
	}
	for _, base := range bases {
		c := m.flowCounters[base]
		last := base + c.count - 1
		m.flowCounters[last].packets = uint64(last)
		q := steeringRequest(uid, 32)
		binary.BigEndian.PutUint32(q[28:], last)
		out := ownerStatus(t, m, 0x93b, q, 32, 0)
		if binary.BigEndian.Uint64(out[16:]) != uint64(last) {
			t.Fatal("counter range alias")
		}
	}
	// The remaining pool is available, but one more counter must fail.
	remaining = 524288 - requested
	for log := byte(19); ; log-- {
		count := 1 << log
		if remaining >= count {
			in := steeringRequest(uid, 16)
			in[14] = log
			bases = append(bases, mustCommand(t, m, 0x939, in))
			remaining -= count
		}
		if log == 0 {
			break
		}
	}
	ownerStatus(t, m, 0x939, steeringRequest(uid, 16), 16, 0xf)
	for _, base := range bases {
		in := steeringRequest(uid, 16)
		binary.BigEndian.PutUint32(in[8:], base)
		mustCommand(t, m, 0x93a, in)
	}
	if len(m.flowCounters) != 0 {
		t.Fatal("reservation leaked")
	}
	in := steeringRequest(uid, 16)
	in[14] = 19
	mustCommand(t, m, 0x939, in)
	m.resetResources()
	if len(m.flowCounters) != 0 {
		t.Fatal("reset leaked counter backing")
	}
}
