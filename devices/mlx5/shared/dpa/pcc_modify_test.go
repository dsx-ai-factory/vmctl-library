// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"
)

func TestPublicPCCModifyRequests(t *testing.T) {
	raw, err := os.ReadFile("testdata/doca-3.3.0109-pcc-modify.json")
	if err != nil {
		t.Fatal(err)
	}
	var captures struct {
		Records []struct {
			Input      string
			OutputSize int `json:"output_size"`
		}
	}
	if err := json.Unmarshal(raw, &captures); err != nil {
		t.Fatal(err)
	}
	if len(captures.Records) != 6 {
		t.Fatal("missing public mode/control cases")
	}
	for i, c := range captures.Records {
		wire, err := hex.DecodeString(c.Input)
		if err != nil {
			t.Fatal(err)
		}
		original := bytes.Clone(wire)
		r, status := DecodePCCModify(wire, c.OutputSize)
		wantOptions := []uint64{0x0017890100000000, 0x1122334455667788, 0x0000450300000000}[i/2]
		control := byte(0)
		if i%2 == 0 {
			control = 3
		}
		if status != 0 || r.ID != 0x123456 || r.Mode != byte(i/2) || r.Control != control || r.Slot != 2 || r.Capacity != 128 || r.ProbeConfiguration != wantOptions {
			t.Fatal(i, r, status)
		}
		if !bytes.Equal(original, wire) {
			t.Fatal("decoder mutated request")
		}
		for _, mutate := range []func([]byte){
			func(b []byte) { b[23] = 1 },            // Unsupported partial mask.
			func(b []byte) { b[16] = 1 },            // Unsupported mask bit.
			func(b []byte) { b[27] = 1 },            // Command QP cannot change.
			func(b []byte) { b[28] = 1; b[51] = 1 }, // CQ list cannot change.
			func(b []byte) { b[48] = 1 },            // Unselected tail.
			func(b []byte) { b[12] = 1 },            // Reserved header.
		} {
			b := bytes.Clone(wire)
			mutate(b)
			if _, status := DecodePCCModify(b, 16); status == 0 {
				t.Fatalf("accepted malformed modify %x", b[:52])
			}
		}
		if _, status := DecodePCCModify(wire[:47], 16); status != 0x50 {
			t.Fatal(status)
		}
		if _, status := DecodePCCModify(wire, 15); status != 0x51 {
			t.Fatal(status)
		}
		binary.BigEndian.PutUint16(wire[2:], 7)
		if r, status := DecodePCCModify(wire, 16); status != 0 || r.Owner != 7 {
			t.Fatal(r, status)
		}
	}
}
