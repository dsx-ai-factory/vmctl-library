// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package mlx5

import (
	"bytes"
	"log"
	"testing"
)

func TestManagementLogfPrefixesAndFormats(t *testing.T) {
	var output bytes.Buffer
	previous, flags := log.Writer(), log.Flags()
	log.SetOutput(&output)
	log.SetFlags(0)
	t.Cleanup(func() { log.SetOutput(previous); log.SetFlags(flags) })
	managementLogf("warning: mlx5 host management: ")("VSC space %#x not supported", 7)
	managementLogf("100% ")("literal") // the prefix is not a format string
	if got, want := output.String(), "warning: mlx5 host management: VSC space 0x7 not supported\n100% literal\n"; got != want {
		t.Fatalf("log = %q, want %q", got, want)
	}
}
