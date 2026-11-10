// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package management

import (
	"fmt"
	"strings"
	"testing"
)

func TestGatewayLogsUnservedAccessesOnce(t *testing.T) {
	g := NewGateway(nil)
	var lines []string
	g.Log = func(format string, args ...any) { lines = append(lines, fmt.Sprintf(format, args...)) }
	g.Write(4, 2, 4)             // CR space
	g.Write(12, g.Read(8, 4), 4) // take the VSC semaphore
	g.Write(16, 0xf0014, 4)      // modeled hw_id
	g.Write(16, 0xf0018, 4)      // unmodeled
	g.Write(16, 0xf0018, 4)      // repeated: logged once
	g.Write(4, 7, 4)             // unsupported space
	if len(lines) != 2 || !strings.Contains(lines[0], "CR-space read 0xf0018") || !strings.Contains(lines[1], "VSC space 0x7 selected") {
		t.Fatalf("log = %q", lines)
	}
}

func TestGatewayLogsUnsupportedICMDOpcode(t *testing.T) {
	g := NewGateway(nil)
	var lines []string
	g.Log = func(format string, args ...any) { lines = append(lines, fmt.Sprintf(format, args...)) }
	g.Write(4, 10, 4)
	g.Write(12, g.Read(8, 4), 4)
	g.Write(20, 1, 4)
	g.Write(16, 1<<31, 4) // ICMD semaphore
	g.Write(4, 1, 4)
	g.Write(20, 0x12340001, 4)
	g.Write(16, 1<<31, 4) // command with go bit
	if len(lines) != 1 || !strings.Contains(lines[0], "ICMD opcode 0x1234 not supported") {
		t.Fatalf("log = %q", lines)
	}
}
