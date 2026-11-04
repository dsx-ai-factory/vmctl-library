// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestBoundGPURejectsIntegerOverflow(t *testing.T) {
	for _, field := range []struct {
		name string
		bits int
	}{
		{"gpu_index", 32}, {"module_id", 8}, {"slot_number", 8},
		{"tray_index", 8}, {"host_id", 8}, {"fabric_state", 8},
		{"fabric_clique_id", 32},
	} {
		t.Run(field.name, func(t *testing.T) {
			root := fakeSysfs(t, testTray, "0000:01:00.0")
			dir := filepath.Join(root, "bus/pci/drivers/nvidia/0000:01:00.0")
			maximum := (uint64(1) << field.bits) - 1
			for _, input := range []struct {
				text  string
				valid bool
			}{
				{strconv.FormatUint(maximum, 10), true},
				{strconv.FormatUint(maximum+1, 10), false},
				{"-1", false},
				{"18446744073709551616", false},
			} {
				write(t, filepath.Join(dir, field.name), input.text)
				_, err := readBoundGPU(dir, "0000:01:00.0")
				if (err == nil) != input.valid {
					t.Fatalf("value %q: accepted=%v, error=%v", input.text, err == nil, err)
				}
			}
		})
	}
}

func TestAtomicProfileIgnoresStaleTemporarySymlink(t *testing.T) {
	dir := t.TempDir()
	output := filepath.Join(dir, "profile.yaml")
	target := filepath.Join(t.TempDir(), "unrelated")
	if err := os.WriteFile(target, []byte("keep me"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, output+".tmp"); err != nil {
		t.Fatal(err)
	}
	if err := writeAtomically(output, []byte("profile"), "profile"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(target)
	if err != nil || string(data) != "keep me" {
		t.Fatalf("unrelated target changed: %q, %v", data, err)
	}
	info, err := os.Lstat(output)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0o644 {
		t.Fatalf("output is not a regular public profile: %v, %v", info, err)
	}
}

func TestAtomicProfileConcurrentWriters(t *testing.T) {
	dir := t.TempDir()
	output := filepath.Join(dir, "profile.yaml")
	const writers = 32
	start := make(chan struct{})
	results := make(chan error, writers)
	want := make(map[string]bool)
	for i := range writers {
		contents := strings.Repeat(fmt.Sprintf("profile-%02d\n", i), 4096)
		want[contents] = true
		go func() {
			<-start
			results <- writeAtomically(output, []byte(contents), "profile")
		}()
	}
	close(start)
	for range writers {
		if err := <-results; err != nil {
			t.Error(err)
		}
	}
	data, err := os.ReadFile(output)
	if err != nil || !want[string(data)] {
		t.Fatalf("output is not one complete profile: %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || entries[0].Name() != "profile.yaml" {
		t.Fatalf("unexpected temporary files: %v, %v", entries, err)
	}
}

func TestAtomicProfileCleansUpAfterRenameFailure(t *testing.T) {
	dir := t.TempDir()
	output := filepath.Join(dir, "profile.yaml")
	if err := os.Mkdir(output, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := writeAtomically(output, []byte("profile"), "profile"); err == nil {
		t.Fatal("replaced a directory with a profile")
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || entries[0].Name() != "profile.yaml" {
		t.Fatalf("temporary file leaked after failure: %v, %v", entries, err)
	}
}
