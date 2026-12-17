// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"testing"
)

func TestDPFKernelCountersCoexistWithDOCAPool(t *testing.T) {
	m, _ := sfManager(t)
	// DPF's kernel networking keeps a legacy 128-counter allocation alive
	// while vendor DOCA requests its minimum 32K pool on the same function.
	kernel := make([]byte, 16)
	kernel[15] = 1
	legacy := mustCommand(t, m, 0x939, kernel)
	m.flowCounters[legacy].packets = 7
	uid := steeringUID(t, m)
	pd := mustCommand(t, m, 0x800, steeringRequest(uid, 16))
	pool := mustCommand(t, m, 0x939, counterPDRequest(uid, pd, 15))
	if pool%32768 != 0 || len(m.flowCounters) != 32768+128 {
		t.Fatal("DOCA pool did not coexist with the kernel allocation")
	}
	for id := legacy; id < legacy+128; id++ {
		if id >= pool && id < pool+32768 {
			t.Fatal("DOCA pool overlaps kernel counters")
		}
	}
	free := steeringRequest(uid, 16)
	binary.BigEndian.PutUint32(free[8:], pool)
	mustCommand(t, m, 0x93a, free)
	if len(m.flowCounters) != 128 || m.flowCounters[legacy].packets != 7 {
		t.Fatal("DOCA cleanup changed kernel counters")
	}
}
