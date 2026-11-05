// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package model

import (
	"encoding/binary"
	"fmt"
	"strings"
	"testing"
)

func accessRegisterInput(reg, opMod uint16, payload int) []byte {
	in := make([]byte, 16+payload)
	binary.BigEndian.PutUint16(in[6:8], opMod)
	binary.BigEndian.PutUint16(in[10:12], reg)
	return in
}

// mlxconfig gives up with exit 3 when an ACCESS_REG query answers BAD_OP, and
// the guest kernel logs only the opcode. The device log must name the register.
func TestRejectedRegisterNamesTheRegisterOnce(t *testing.T) {
	m, _ := newTestModel(t)
	m.enabled, m.initialized = true, true
	m.CaptureAttachment = "dpu"
	var lines []string
	m.RegisterRejectLog = func(format string, args ...any) { lines = append(lines, fmt.Sprintf(format, args...)) }
	in := accessRegisterInput(0x9035, 1, 64)
	for range 3 {
		if out := firmware(t, m, 0x805, in, len(in)); out[0] != 2 {
			t.Fatalf("unknown register status %#x, want BAD_OP", out[0])
		}
	}
	// Reported on the 1st and 2nd occurrence, not the 3rd.
	if len(lines) != 2 {
		t.Fatalf("got %d reports, want 2: %q", len(lines), lines)
	}
	for _, want := range []string{"attachment=dpu", "register=0x9035", "op_mod=1 (query)", "payload=64B", "status=0x2 (bad operation)", "handler=model", "count=1"} {
		if !strings.Contains(lines[0], want) {
			t.Fatalf("report %q lacks %q", lines[0], want)
		}
	}
	if !strings.Contains(lines[1], "count=2") {
		t.Fatalf("second report %q lacks count=2", lines[1])
	}
}

func TestRejectedRegisterReportsTheAuthorityAndPowersOfTwo(t *testing.T) {
	m, _ := newTestModel(t)
	m.enabled, m.initialized = true, true
	m.RegisterAccess = func(uint16, bool, []byte) (byte, bool) { return 0x2, true }
	var lines []string
	m.RegisterRejectLog = func(format string, args ...any) { lines = append(lines, fmt.Sprintf(format, args...)) }
	in := accessRegisterInput(0x9024, 0, 268)
	for range 8 {
		firmware(t, m, 0x805, in, len(in))
	}
	if len(lines) != 4 { // counts 1, 2, 4, 8
		t.Fatalf("got %d reports, want 4: %q", len(lines), lines)
	}
	if !strings.Contains(lines[0], "register=0x9024 (MNVDA)") || !strings.Contains(lines[0], "op_mod=0 (write)") || !strings.Contains(lines[0], "handler=authority") {
		t.Fatalf("authority report %q", lines[0])
	}
	if !strings.Contains(lines[3], "count=8") {
		t.Fatalf("fourth report %q lacks count=8", lines[3])
	}
}

func TestRejectedRegisterIgnoresSuccess(t *testing.T) {
	m, _ := newTestModel(t)
	m.enabled, m.initialized = true, true
	var lines []string
	m.RegisterRejectLog = func(format string, args ...any) { lines = append(lines, fmt.Sprintf(format, args...)) }
	in := accessRegisterInput(0x6001, 1, 64)
	if out := firmware(t, m, 0x805, in, len(in)); out[0] != 0 {
		t.Fatalf("NODE_DESC query status %#x", out[0])
	}
	if len(lines) != 0 {
		t.Fatalf("successful access was reported: %q", lines)
	}
}
