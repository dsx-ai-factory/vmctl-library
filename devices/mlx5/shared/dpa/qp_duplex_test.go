// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"
)

func TestPublicDuplexQPCreate(t *testing.T) {
	raw, err := os.ReadFile("testdata/flexio-duplex-qp.json")
	if err != nil {
		t.Fatal(err)
	}
	var records []struct {
		Input string
		SQ    uint `json:"log_sq"`
		RQ    uint `json:"log_rq"`
	}
	if err := json.Unmarshal(raw, &records); err != nil {
		t.Fatal(err)
	}
	if len(records) != 2 {
		t.Fatal(len(records))
	}
	for _, record := range records {
		in, err := hex.DecodeString(record.Input)
		if err != nil {
			t.Fatal(err)
		}
		saved := append([]byte(nil), in...)
		got, status := DecodeDuplexQPCreate(in, 16)
		if status != 0 || got.LogSize != record.SQ || got.LogReceiveSize != record.RQ || got.PD != 1 || got.UAR != 1 || got.RingMemory != 1 || got.DoorbellMemory != 1 || got.RingOffset != 0x3000 || got.DoorbellOffset != 0x4000 {
			t.Fatal(got, status)
		}
		if !bytes.Equal(saved, in) {
			t.Fatal("mutated caller request")
		}
		for _, offset := range []int{33, 34, 196, 232, 268} {
			bad := append([]byte(nil), in...)
			if offset == 33 {
				bad[offset] |= 1
			} else {
				bad[offset] ^= 0x80
			}
			if _, status := DecodeDuplexQPCreate(bad, 16); status == 0 {
				t.Fatal("invalid flags accepted", offset)
			}
		}
	}
}

func TestDuplexQPLayoutBounds(t *testing.T) {
	for _, tc := range []struct {
		sq, rq                    uint
		offset, wantSQ, wantTotal uint64
	}{
		{2, 2, 0x3000, 0x3040, 320},
		{4, 3, 0x3000, 0x3080, 1152},
		{15, 15, 0, 524288, 2621440},
	} {
		r := DuplexQPCreate{SendQPCreate: SendQPCreate{LogSize: tc.sq, RingOffset: tc.offset}, LogReceiveSize: tc.rq}
		got, err := r.Layout()
		if err != nil || got.ReceiveOffset != tc.offset || got.SendOffset != tc.wantSQ || got.TotalBytes != tc.wantTotal || got.ReceiveBytes+got.SendBytes != got.TotalBytes {
			t.Fatal(got, err)
		}
	}
	for _, r := range []DuplexQPCreate{
		{SendQPCreate: SendQPCreate{LogSize: 16}},
		{LogReceiveSize: 16},
		{SendQPCreate: SendQPCreate{RingOffset: 1}},
		{SendQPCreate: SendQPCreate{RingOffset: ^uint64(0) - 63}},
	} {
		if _, err := r.Layout(); err != ErrRange {
			t.Fatal("invalid layout accepted", r, err)
		}
	}
}
