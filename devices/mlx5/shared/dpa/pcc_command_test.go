// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"
)

func TestPublicPCCCreateEnvelopes(t *testing.T) {
	raw, err := os.ReadFile("testdata/doca-3.3.0109-pcc-create.json")
	if err != nil {
		t.Fatal(err)
	}
	var records []struct {
		Input string
		Args  []uint64
	}
	if err := json.Unmarshal(raw, &records); err != nil {
		t.Fatal(err)
	}
	if len(records) != 6 {
		t.Fatal(len(records))
	}
	for i, record := range records {
		in, err := hex.DecodeString(record.Input)
		if err != nil {
			t.Fatal(err)
		}
		r, status := DecodePCCCreate(in, 16)
		if status != 0 || r.CommandQP != 0x123456 || r.Mode != byte(i/2) || r.Slot != 2 || len(r.CQs) != 2 || r.CQs[0] != 0x1234 || r.CQs[1] != 0x5678 || r.Capacity != 128 {
			t.Fatal(i, r, status)
		}
		want := byte(0)
		if i%2 == 0 {
			want = 3
		}
		if r.Control != want {
			t.Fatal(r.Control, want)
		}
		bad := append([]byte(nil), in...)
		bad[48+2*4] = 1
		if _, s := DecodePCCCreate(bad, 16); s != 3 {
			t.Fatal("nonzero unused queue", s)
		}
		bad = append([]byte(nil), in...)
		bad[28] = 129
		if _, s := DecodePCCCreate(bad, 16); s != 3 {
			t.Fatal("queue count overflow", s)
		}
		bad = append([]byte(nil), in...)
		bad[29] |= 1
		if _, s := DecodePCCCreate(bad, 16); s != 3 {
			t.Fatal("reserved bits", s)
		}
	}
}
