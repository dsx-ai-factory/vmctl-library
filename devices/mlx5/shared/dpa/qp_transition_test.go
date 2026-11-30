// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"
)

func TestPublicQPTransitions(t *testing.T) {
	raw, err := os.ReadFile("testdata/flexio-26.01.3154-qp-transitions.json")
	if err != nil {
		t.Fatal(err)
	}
	var rows []struct{ Input string }
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatal(err)
	}
	for i, row := range rows {
		in, err := hex.DecodeString(row.Input)
		if err != nil {
			t.Fatal(err)
		}
		binary.BigEndian.PutUint32(in[8:], 7)
		if i == 1 {
			binary.BigEndian.PutUint32(in[44:], 8)
		}
		if i == 0 {
			in[170] = 0x40
		}
		r, s := DecodeQPTransition(in, 16)
		if s != 0 || r.ID != 7 || r.From != byte(i) || r.To != byte(i+1) {
			t.Fatal(r, s)
		}
		if i == 0 && r.Context[146] != 0x40 {
			t.Fatal("lost receive permission")
		}
		for _, off := range []int{4, 12, 16, 255, 463} {
			bad := append([]byte(nil), in...)
			bad[off] = 1
			if _, s := DecodeQPTransition(bad, 16); s == 0 {
				t.Fatal(i, off)
			}
		}
	}
}
