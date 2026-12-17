//go:build !connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"testing"
)

func TestAdvertisedCounterBulkSupportsKernelPoolLifecycle(t *testing.T) {
	m, _ := bf4HWSManager(t)
	caps := m.maximumCaps()
	if got := get(caps[:], "cmd_hca_cap", "flow_counter_bulk_alloc"); got != 1 {
		t.Fatalf("kernel counter pool requires supported 128-counter allocation, capability=%d", got)
	}
	baseCaps := generalCaps()
	if get(baseCaps[:], "cmd_hca_cap", "flow_counter_bulk_alloc") != 1 {
		t.Fatal("ordinary function counter allocation capability differs")
	}
	for cycle := 0; cycle < 2; cycle++ {
		request := make([]byte, 16)
		request[15] = 1 // MLX5_FC_BULK_128, not a logarithmic allocation.
		base := mustCommand(t, m, 0x939, request)
		if base%128 != 0 || len(m.flowCounters) != 128 {
			t.Fatalf("invalid kernel counter block base=%d count=%d", base, len(m.flowCounters))
		}
		for offset := uint32(0); offset < 128; offset++ {
			counter := m.flowCounters[base+offset]
			if counter == nil || counter.base != base || counter.count != 128 {
				t.Fatalf("missing counter %d", offset)
			}
			counter.packets = uint64(offset + 1)
		}
		query := make([]byte, 32)
		binary.BigEndian.PutUint16(query[26:], 128)
		binary.BigEndian.PutUint32(query[28:], base)
		reply := firmware(t, m, 0x93b, query, 16+128*16)
		if reply[0] != 0 {
			t.Fatalf("bulk query rejected: %x", reply[:16])
		}
		for offset := 0; offset < 128; offset++ {
			if got := binary.BigEndian.Uint64(reply[16+offset*16:]); got != uint64(offset+1) {
				t.Fatalf("counter %d packets=%d", offset, got)
			}
		}
		release := make([]byte, 16)
		binary.BigEndian.PutUint32(release[8:], base)
		mustCommand(t, m, 0x93a, release)
		if len(m.flowCounters) != 0 {
			t.Fatal("kernel pool release leaked counters")
		}
		if out := firmware(t, m, 0x93a, release, 16); out[0] != 5 {
			t.Fatalf("duplicate release status=%d", out[0])
		}
	}
}

func TestSFAndHostCounterQueriesCoverAlignedKernelWindow(t *testing.T) {
	parent, _ := sfManager(t)
	if out := firmware(t, parent, opAllocSF, sfRequest(SFBaseID, 16), 16); out[0] != 0 {
		t.Fatal(out)
	}
	host, _ := newTestModel(t)
	sf := parent.sfs[0].model
	for name, m := range map[string]*Model{"host": host, "sf": sf} {
		for _, caps := range [][256]byte{m.maximumCaps(), m.caps} {
			count := uint64(1) << get(caps[:], "cmd_hca_cap", "log_max_flow_counter_bulk")
			if count < 4 || count > flowCounterBulk || (get(caps[:], "cmd_hca_cap", "max_flow_counter_31_16")<<16|get(caps[:], "cmd_hca_cap", "max_flow_counter_15_0")) != flowCounterLimit {
				t.Fatalf("%s counter queries cannot cover four-aligned aging window: %d", name, count)
			}
		}
	}
}
