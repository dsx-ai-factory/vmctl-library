// SPDX-License-Identifier: MIT
// Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSelections(t *testing.T) {
	for i := byte(0); i < 4; i++ {
		got, err := bitsFor(selections(i), 0)
		if got != i || err != nil {
			t.Fatal(i, got, err)
		}
	}
	if _, err := bitsFor(map[string]string{"InternalCPUModel": "unknown"}, 0); err == nil {
		t.Fatal("accepted invalid enum")
	}
	v, err := bitsFor(map[string]string{"InternalCPUModel": "Separated"}, 1)
	if v != 3 || err != nil {
		t.Fatal("partial patch", v, err)
	}
}

func TestMirrorEraseUsesDeviceAcknowledgment(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	script := `#!/bin/sh
case "$3" in
 w3@0x52) [ "$4 $5 $6" = "2 1 49" ] ;;
 r7@0x52) echo "0x01 0x02 0x03 0x01 0xe1 0x01 ${ACK}" ;;
 *) exit 1 ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "i2ctransfer"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ACK", "0x31")
	if err := mirrorErase("1"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ACK", "0x30")
	if err := mirrorErase("1"); err == nil {
		t.Fatal("accepted stale device value")
	}
}
