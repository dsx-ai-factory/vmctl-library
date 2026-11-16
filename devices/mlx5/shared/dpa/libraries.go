// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"bytes"
	"debug/elf"
	"fmt"
	"io"
	"io/fs"
	"strings"
)

// SnapshotLibraries owns a bounded set of explicitly provisioned RV64 user
// libraries. Full segment and relocation validation happens when loading the
// dependent application. This does not provide or execute NIC firmware.
func SnapshotLibraries(input map[string][]byte) (map[string][]byte, error) {
	if len(input) > 8 {
		return nil, ErrLimit
	}
	result := make(map[string][]byte, len(input))
	total := 0
	for name, raw := range input {
		if !libraryName(name) {
			return nil, ErrRange
		}
		if len(raw) > maxImageFile || total > (64<<20)-len(raw) {
			return nil, ErrLimit
		}
		total += len(raw)
		if err := validateELFTables(raw); err != nil {
			return nil, fmt.Errorf("DPA library %q: %w", name, err)
		}
		f, err := elf.NewFile(bytes.NewReader(raw))
		if err != nil {
			return nil, err
		}
		if f.Machine != elf.EM_RISCV || f.Class != elf.ELFCLASS64 || f.Data != elf.ELFDATA2LSB || f.Type != elf.ET_DYN {
			return nil, fmt.Errorf("DPA library %q: unsupported ELF identity", name)
		}
		result[name] = bytes.Clone(raw)
	}
	return result, nil
}
func libraryName(name string) bool {
	return fs.ValidPath(name) && name != "." && !strings.ContainsAny(name, "/\\")
}

// ReadLibraries loads only named files under dpa/ in the device's filesystem
// capability. Call at attachment, never from a register or interpreter callback.
func ReadLibraries(files fs.FS, names []string) (map[string][]byte, error) {
	if len(names) > 8 {
		return nil, ErrLimit
	}
	raw := make(map[string][]byte, len(names))
	total := 0
	for _, name := range names {
		if !libraryName(name) || files == nil {
			return nil, ErrRange
		}
		if _, exists := raw[name]; exists {
			return nil, ErrRange
		}
		file, err := files.Open("dpa/" + name)
		if err != nil {
			return nil, err
		}
		data, readErr := io.ReadAll(io.LimitReader(file, maxImageFile+1))
		closeErr := file.Close()
		if readErr != nil {
			return nil, readErr
		}
		if closeErr != nil {
			return nil, closeErr
		}
		if len(data) > maxImageFile {
			return nil, ErrLimit
		}
		if total > (64<<20)-len(data) {
			return nil, ErrLimit
		}
		total += len(data)
		raw[name] = data
	}
	return SnapshotLibraries(raw)
}
