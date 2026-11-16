// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package main

import (
	"fmt"
	"github.com/NVIDIA/vmctl/devices/connectx9/model"
	"github.com/NVIDIA/vmctl/pkg/device/native"
	"strconv"
)

func configureLinkRate(s *native.Setup, m *model.Model) error {
	value, _ := s.Parameter("link_rate_mbps")
	if value == "" {
		return nil
	}
	rate, err := strconv.ParseUint(value, 10, 32)
	if err != nil {
		return fmt.Errorf("invalid link_rate_mbps: %w", err)
	}
	if err := m.SetLinkRateMbps(uint32(rate)); err != nil {
		return fmt.Errorf("invalid link_rate_mbps: %w", err)
	}
	return nil
}
