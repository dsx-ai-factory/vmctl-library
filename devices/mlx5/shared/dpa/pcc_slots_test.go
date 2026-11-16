// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import "testing"

func TestPCCSlotCommitFailurePreservesStagedBatch(t *testing.T) {
	var slots PCCSlots
	if err := slots.Apply(3, 0, 0, 0, nil); err != nil {
		t.Fatal(err)
	}
	staged := slots.Snapshot()
	if !staged[0].Present {
		t.Fatal("zero-valued slot lost")
	}
	rejected := func(candidate [8]PCCSlot) error {
		if !candidate[0].Present || !candidate[7].Present || candidate[7].Configuration != 0x1234 {
			t.Fatal(candidate)
		}
		candidate[0] = PCCSlot{} // Must not mutate stored state.
		return ErrBusy
	}
	if err := slots.Apply(0, 7, 1, 0x1234, rejected); err != ErrBusy || slots.Snapshot() != staged {
		t.Fatal("failed activation changed slots", err)
	}
	if err := slots.Apply(0, 7, 1, 0x1234, nil); err != ErrPermission || slots.Snapshot() != staged {
		t.Fatal(err)
	}
	calls := 0
	if err := slots.Apply(0, 7, 1, 0x1234, func([8]PCCSlot) error { calls++; return nil }); err != nil || calls != 1 {
		t.Fatal(err, calls)
	}
	accepted := slots.Snapshot()
	for _, v := range []struct {
		control, slot, mode byte
		options             uint64
	}{{3, 8, 0, 0}, {1, 0, 0, 0}, {3, 0, 3, 0}, {3, 0, 0, 1}, {3, 0, 2, 1 << 63}} {
		if err := slots.Apply(v.control, v.slot, v.mode, v.options, nil); err != ErrRange || slots.Snapshot() != accepted {
			t.Fatal(v, err)
		}
	}
}
