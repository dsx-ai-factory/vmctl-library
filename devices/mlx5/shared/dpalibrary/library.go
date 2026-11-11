// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

// Package dpalibrary supplies the pinned RV64 application support library
// embedded in BF4 and CX9 device packages. It does not contain NIC firmware.
package dpalibrary

import (
	"crypto/sha256"
	"embed"
	"fmt"

	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
)

const Name = "libflexio-al-cp.so"
const SHA256 = "d738acc4a071e6366b1ba2c1570f18c5b81ceef3ceddfc54f182247f5167c2f1"

//go:embed dpa/libflexio-al-cp.so
var files embed.FS

// Load returns validated, owned library bytes without accessing device storage.
func Load(names []string) (map[string][]byte, error) {
	libraries, err := dpa.ReadLibraries(files, names)
	if err != nil {
		return nil, fmt.Errorf("load embedded DPA libraries (run shared/dpalibrary/prepare.py before building): %w", err)
	}
	for name, raw := range libraries {
		if name != Name || fmt.Sprintf("%x", sha256.Sum256(raw)) != SHA256 {
			return nil, fmt.Errorf("embedded DPA library %q does not match the pinned FlexIO payload", name)
		}
	}
	return libraries, nil
}
