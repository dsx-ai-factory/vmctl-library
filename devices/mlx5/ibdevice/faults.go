// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package ibdevice

import (
	"fmt"
	"strconv"

	"github.com/nvidia-dev/vmctl/devices/mlx5/model"
	"github.com/nvidia-dev/vmctl/internal/diagnostic"
)

func faultParameters(port string, parameter func(string) (string, bool)) (model.InfiniBandFaultConfig, error) {
	mode, _ := parameter("fault_mode")
	target, targetSet := parameter("fault_target")
	count, countSet := parameter("fault_count")
	skip, skipSet := parameter("fault_skip")
	selected, portSet := parameter("fault_port")
	c := model.InfiniBandFaultConfig{Mode: mode, Target: target}
	if mode == "" || mode == "off" {
		if targetSet || countSet || skipSet || portSet {
			return c, failure(diagnostic.CodeInvalidInput, "Disabled InfiniBand fault injection has active attachment parameters", port, nil)
		}
		return c, nil
	}
	c.Count = 1
	c.Port = "b"
	if portSet {
		c.Port = selected
		if selected != "a" && selected != "b" {
			return c, failure(diagnostic.CodeInvalidInput, "Invalid InfiniBand fault port", port, fmt.Errorf("expected a or b; actual %q", selected))
		}
	}
	for _, field := range []struct {
		name, value string
		set         bool
		destination *uint32
	}{{"fault_count", count, countSet, &c.Count}, {"fault_skip", skip, skipSet, &c.Skip}} {
		if !field.set {
			continue
		}
		value, err := strconv.ParseUint(field.value, 10, 32)
		if err != nil {
			return c, failure(diagnostic.CodeInvalidInput, "Invalid InfiniBand fault parameter", port, fmt.Errorf("%s=%q: %w", field.name, field.value, err))
		}
		*field.destination = uint32(value)
	}
	return c, nil
}
