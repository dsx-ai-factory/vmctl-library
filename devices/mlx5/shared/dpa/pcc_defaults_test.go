// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"
)

func TestPublicPCCDefaultActivationEnvelope(t *testing.T) {
	raw, err := os.ReadFile("testdata/doca-pcc-defaults.json")
	if err != nil {
		t.Fatal(err)
	}
	var captured struct {
		Records []struct {
			SlotCount  int    `json:"slot_count"`
			Slots      string `json:"initialized_slots"`
			Input      string
			OutputSize int `json:"output_size"`
			Return     int
		}
	}
	if err := json.Unmarshal(raw, &captured); err != nil {
		t.Fatal(err)
	}
	if len(captured.Records) != 3 {
		t.Fatal("missing default captures")
	}
	for _, record := range captured.Records {
		slots, err := hex.DecodeString(record.Slots)
		if err != nil || len(slots) != 32*record.SlotCount || record.Return != 0 {
			t.Fatal(record, err)
		}
		for i := 0; i < record.SlotCount; i++ {
			want := byte(0)
			if i == 0 {
				want = 1
			}
			if slots[i*32+30] != want {
				t.Fatal("unexpected default slot enable", i)
			}
		}
		in, err := hex.DecodeString(record.Input)
		if err != nil {
			t.Fatal(err)
		}
		request, status := DecodePCCCreate(in, record.OutputSize)
		if status != 0 || request.Control != 0 || request.Slot != 0 || request.Mode != 0 || request.ProbeConfiguration != 0 || request.CommandQP != 23 || len(request.CQs) != 1 || request.CQs[0] != 7 {
			t.Fatal("public default activation envelope", request, status)
		}
		var batch PCCSlots
		calls := 0
		err = batch.Apply(request.Control, request.Slot, request.Mode, request.ProbeConfiguration, func(candidate [8]PCCSlot) error {
			calls++
			if candidate[0] != (PCCSlot{Present: true}) {
				t.Fatal(candidate)
			}
			for _, slot := range candidate[1:] {
				if slot.Present {
					t.Fatal("unexpected enabled probe slot")
				}
			}
			return nil
		})
		if err != nil || calls != 1 {
			t.Fatal("default create must commit immediately", calls, err)
		}
	}
}
