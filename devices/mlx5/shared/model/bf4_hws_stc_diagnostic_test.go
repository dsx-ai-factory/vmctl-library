//go:build !connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"fmt"
	"strings"
	"testing"
)

func TestSTCTableJumpRejectionDiagnostic(t *testing.T) {
	m, _ := bf4HWSManager(t)
	uid, other := steeringUID(t, m), steeringUID(t, m)
	in := hwsRequest(uid, 0x40, 0, 144)
	in[12], in[33] = 2, 0xb
	id := mustCommand(t, m, 0xa00, in)
	var lines []string
	m.ResourceTrace = func(format string, args ...any) { lines = append(lines, fmt.Sprintf(format, args...)) }
	for _, tc := range []struct {
		name   string
		exists bool
		owner  uint16
		kind   byte
		want   string
	}{
		{"missing", false, 0, 0, "exists=false"},
		{"foreign", true, other, 4, fmt.Sprintf("table_owner=%d", other)},
		{"direction", true, uid, 0, "expected_kind=4 table_kind=0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			target := uint32(0xffffff)
			if tc.exists {
				req := steeringRequest(tc.owner, 64)
				req[16] = tc.kind
				target = mustCommand(t, m, 0x930, req)
			}
			lines = nil
			ownerStatus(t, m, 0xa01, stcModify(uid, id, 1, 0x82, 3, target), 16, 3)
			if !strings.Contains(strings.Join(lines, "\n"), tc.want) {
				t.Fatalf("missing diagnostic %q: %v", tc.want, lines)
			}
		})
	}
}
