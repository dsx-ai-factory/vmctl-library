// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"encoding/binary"
	"encoding/hex"
	"testing"
)

func TestPublicPCCProbePriorityBody(t *testing.T) {
	// Actual unchanged public SPCX setter writes, captured immediately before
	// ECALL11 with synthetic queue/hint allocation. No completion was supplied.
	const capture = "00000000123456080000000000abcdef00000000000000010000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000030000000000000000000000000000000000000000000000000000000000000000000000000"
	wqe, err := hex.DecodeString(capture)
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecodePCCProbePriority(wqe)
	if err != nil || got != (PCCProbePriority{QPN: 0xabcdef, Enabled: true, DSCP: 48}) {
		t.Fatal(got, err)
	}
	for _, dscp := range []uint32{0, 1, 10, 48, 63} {
		binary.BigEndian.PutUint32(wqe[88:92], dscp)
		got, err := DecodePCCProbePriority(wqe)
		if err != nil || !got.Enabled || got.DSCP != byte(dscp) {
			t.Fatal(got, err)
		}
	}
	for n := 0; n < 128; n++ {
		if _, err := DecodePCCProbePriority(wqe[:n]); err != ErrRange {
			t.Fatal("truncated WQE", n, err)
		}
	}
	if _, err := DecodePCCProbePriority(append(append([]byte(nil), wqe...), 0)); err != ErrRange {
		t.Fatal("oversized WQE", err)
	}
	for _, change := range []struct {
		offset int
		value  uint32
	}{{12, 0}, {12, 0x1000000}, {20, 2}, {88, 64}, {88, 0x10000000}} {
		bad := append([]byte(nil), wqe...)
		binary.BigEndian.PutUint32(bad[change.offset:], change.value)
		if got, err := DecodePCCProbePriority(bad); err != ErrRange || got != (PCCProbePriority{}) {
			t.Fatal("invalid update admitted", change, got, err)
		}
	}
	binary.BigEndian.PutUint32(wqe[20:24], 0)
	if _, err := DecodePCCProbePriority(wqe); err != ErrRange {
		t.Fatal("disable with nonzero DSCP", err)
	}
	binary.BigEndian.PutUint32(wqe[88:92], 0)
	got, err = DecodePCCProbePriority(wqe)
	if err != nil || got.Enabled || got.DSCP != 0 || got.QPN != 0xabcdef {
		t.Fatal(got, err)
	}
}
