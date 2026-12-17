//go:build nativecheckpoint && linux && cgo

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package checkpoint_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/NVIDIA/vmctl/internal/subprocess"
)

// This opt-in test builds the real BF4/CX9 libraries and drives the public C ABI.
// It requires the same prepared option-ROM assets as the device command tests.
func TestNativeDeviceCheckpointLifecycle(t *testing.T) {
	for _, name := range []string{"bf4", "connectx9"} {
		t.Run(name, func(t *testing.T) {
			output := t.TempDir()
			source, err := filepath.Abs(filepath.Join("../../..", name, "cmd", name))
			if err != nil {
				t.Fatal(err)
			}
			tags := ""
			if name == "connectx9" {
				tags = "connectx9"
			}
			if err := subprocess.Run(t.Context(), subprocess.Spec{Operation: "build checkpoint ABI fixture", Executable: "go", Arguments: []string{"build", "-tags", tags, "-buildmode=c-shared", "-o", filepath.Join(output, name+".so"), "."}, Directory: source, CaptureOutput: true}); err != nil {
				t.Fatal(err)
			}
			descriptor, err := subprocess.Output(t.Context(), subprocess.Spec{Operation: "describe checkpoint ABI fixture", Executable: "go", Arguments: []string{"run", "-tags", tags, "."}, Directory: source})
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(output, name+".json"), descriptor, 0600); err != nil {
				t.Fatal(err)
			}
			if err := subprocess.Run(t.Context(), subprocess.Spec{Operation: "exercise checkpoint ABI", Executable: "python3", Arguments: []string{"testdata/native_lifecycle.py", name, output}, CaptureOutput: true}); err != nil {
				var failure *subprocess.Failure
				if errors.As(err, &failure) {
					t.Fatalf("%v\n%s", err, failure.Output)
				}
				t.Fatal(err)
			}
		})
	}
}
