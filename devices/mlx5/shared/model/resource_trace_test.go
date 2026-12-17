// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"fmt"
	"strings"
	"testing"
)

func TestResourceRejectionInventoryRequiresDebugTrace(t *testing.T) {
	m, _ := newTestModel(t)
	m.ConfigureFunction(true, true, 9, nil)
	m.enabled, m.initialized = true, true
	for i := 0; i < ingressMetadataLimit; i++ {
		mustCommand(t, m, 0x940, metadataRequest(uint32(i)))
	}
	var lines []string
	m.ResourceTrace = func(format string, args ...any) { lines = append(lines, fmt.Sprintf(format, args...)) }
	for _, debug := range []bool{false, true} {
		m.ResourceTraceAll = debug
		lines = nil
		if status := firmware(t, m, 0x940, metadataRequest(1), 16)[0]; status != 0xf {
			t.Fatalf("debug=%t: status=%x, want resource exhaustion", debug, status)
		}
		text := strings.Join(lines, "\n")
		if !strings.Contains(text, "mlx5 lifecycle") {
			t.Fatal("missing concise command diagnostic")
		}
		if got := strings.Contains(text, "mlx5 inventory begin"); got != debug {
			t.Fatalf("debug=%t: full inventory emitted=%t (%d log records)", debug, got, len(lines))
		}
		if !debug && len(lines) > 3 {
			t.Fatalf("ordinary rejection emitted %d log records", len(lines))
		}
	}
}
