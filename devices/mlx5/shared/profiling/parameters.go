// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package profiling

import (
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/statistics"
	"github.com/NVIDIA/vmctl/internal/diagnostic"
	"github.com/NVIDIA/vmctl/pkg/device/native"
)

// Enabled preserves mlx5's opt-in parameter contract across device models.
func Enabled(value string, configured bool) (bool, error) {
	if !configured {
		return false, nil
	}
	switch value {
	case "true":
		return true, nil
	case "false":
		return false, nil
	default:
		return false, &diagnostic.Error{Code: diagnostic.CodeInvalidInput,
			Summary: "mlx5 profiling setting is invalid", Hint: "set parameters.profiling to true or false"}
	}
}

// StatisticsFor allocates no counters when profiling is disabled.
func StatisticsFor(s *native.Setup) (*statistics.Collection, error) {
	enabled, err := Enabled(s.Parameter("profiling"))
	if err != nil || !enabled {
		return nil, err
	}
	return &statistics.Collection{}, nil
}

// StateEnabled separately opts an attachment into steering snapshots.
// Profiling alone never exposes model state.
func StateEnabled(value string, configured bool, profiling bool) (bool, error) {
	if !configured || value == "false" {
		return false, nil
	}
	if value != "true" || !profiling {
		return false, &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "mlx5 state_dump setting is invalid", Hint: "set parameters.state_dump to true or false; true also requires parameters.profiling=true"}
	}
	return true, nil
}
