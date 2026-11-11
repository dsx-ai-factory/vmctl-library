// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package dpalibrary

import (
	"crypto/sha256"
	"fmt"
	"testing"
)

func TestEmbeddedLibraryWithoutDeviceFilesystem(t *testing.T) {
	first, err := Load([]string{Name})
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(first[Name])); got != SHA256 {
		t.Fatalf("digest %s", got)
	}
	// Each device owns its snapshot; writes cannot poison another attachment.
	first[Name][0] = 0
	second, err := Load([]string{Name})
	if err != nil {
		t.Fatal(err)
	}
	if second[Name][0] != 0x7f {
		t.Fatal("device snapshots share writable storage")
	}
}

func TestEmbeddedLibraryRejectsUnknownAndUnsafeNames(t *testing.T) {
	for _, names := range [][]string{{"missing.so"}, {"../" + Name}, {Name, Name}} {
		if _, err := Load(names); err == nil {
			t.Fatalf("accepted %v", names)
		}
	}
}
