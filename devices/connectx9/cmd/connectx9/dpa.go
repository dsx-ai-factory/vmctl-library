// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package main

import (
	"fmt"
	"github.com/NVIDIA/vmctl/devices/connectx9/model"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpalibrary"
	"github.com/NVIDIA/vmctl/pkg/device/native"
	"strconv"
	"strings"
)

func configureDPALibraries(s *native.Setup, m *model.Model) error {
	names, _ := s.Parameter("dpa_libraries")
	if names == "" {
		return nil
	}
	libraries, err := dpalibrary.Load(strings.Split(names, ","))
	if err != nil {
		return err
	}
	return m.ConfigureDPALibraries(libraries)
}

func configurePCCReactionPoint(s *native.Setup, m *model.Model) error {
	value, _ := s.Parameter("pcc_rp")
	if value == "" {
		return nil
	}
	enabled, err := strconv.ParseBool(value)
	if err != nil {
		return fmt.Errorf("invalid pcc_rp: %w", err)
	}
	return m.ConfigurePCCReactionPoint(enabled)
}
