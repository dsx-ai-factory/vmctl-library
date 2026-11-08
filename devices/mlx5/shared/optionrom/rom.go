// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

// Package optionrom shares the ARM64 boot driver between mlx5 entrypoints.
package optionrom

import (
	"embed"
	"fmt"
	"io/fs"

	"github.com/nvidia-dev/vmctl/internal/diagnostic"
	"github.com/nvidia-dev/vmctl/pkg/device/native"
)

//go:embed rom/*
var files embed.FS

// Attach declares the pinned iPXE ROM on the host function only. A missing
// generated ROM fails the build's descriptor step instead of disabling boot.
func Attach(s *native.Setup, deviceID uint16) error {
	if s.Port() != "host" {
		return nil
	}
	image, err := load(files, deviceID)
	if err != nil {
		return err
	}
	return s.PCIOptionROM(image)
}

func load(source fs.FS, deviceID uint16) ([]byte, error) {
	image, err := fs.ReadFile(source, fmt.Sprintf("rom/15b3%04x/15b3%04x.efirom", deviceID, deviceID))
	if err != nil {
		return nil, &diagnostic.Error{Code: diagnostic.CodeUnavailable, Summary: "mlx5 family UEFI ROM is unavailable", Hint: fmt.Sprintf("run devices/mlx5/cmd/mlx5-device-uefi/build-rom.sh 15b3%04x before building the device", deviceID), Cause: err}
	}
	return image, nil
}
