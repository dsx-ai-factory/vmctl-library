// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"
)

func TestPublicPCCProbeSlotBatch(t *testing.T) {
	raw, err := os.ReadFile("testdata/doca-pcc-batch.json")
	if err != nil {
		t.Fatal(err)
	}
	var batches []struct {
		Deferred int
		Records  []struct{ Input string }
	}
	if err := json.Unmarshal(raw, &batches); err != nil {
		t.Fatal(err)
	}
	if len(batches) != 2 {
		t.Fatal(len(batches))
	}
	for _, batch := range batches {
		if len(batch.Records) != 2 {
			t.Fatal(len(batch.Records))
		}
		in, err := hex.DecodeString(batch.Records[0].Input)
		if err != nil {
			t.Fatal(err)
		}
		create, status := DecodePCCCreate(in, 16)
		if status != 0 || create.Control != 3 || create.Slot != 0 || create.CommandQP != 23 || len(create.CQs) != 1 || create.CQs[0] != 7 {
			t.Fatal(create, status)
		}
		in, err = hex.DecodeString(batch.Records[1].Input)
		if err != nil {
			t.Fatal(err)
		}
		modify, status := DecodePCCModify(in, 16)
		control := byte(0)
		if batch.Deferred != 0 {
			control = 3
		}
		if status != 0 || modify.Control != control || modify.Slot != 1 || modify.ID != 0x123456 {
			t.Fatal(modify, status)
		}
		var slots PCCSlots
		calls := 0
		commit := func(candidate [8]PCCSlot) error {
			calls++
			if !candidate[0].Present || !candidate[1].Present {
				t.Fatal("incomplete batch committed", candidate)
			}
			return nil
		}
		if err := slots.Apply(create.Control, create.Slot, create.Mode, create.ProbeConfiguration, commit); err != nil {
			t.Fatal(err)
		}
		if calls != 0 {
			t.Fatal("early activation")
		}
		if err := slots.Apply(modify.Control, modify.Slot, modify.Mode, modify.ProbeConfiguration, commit); err != nil {
			t.Fatal(err)
		}
		want := 1
		if batch.Deferred != 0 {
			want = 0
		}
		if calls != want {
			t.Fatal("incorrect activation count", calls)
		}

	}
}
