// SPDX-License-Identifier: Apache-2.0
package main

import (
	"fmt"
	"github.com/nvidia-dev/vmctl/devices/connectx9/model"
	"github.com/nvidia-dev/vmctl/devices/mlx5/shared/dpa"
	"github.com/nvidia-dev/vmctl/pkg/device/native"
	"strconv"
	"strings"
)

func configureDPALibraries(s *native.Setup, m *model.Model) error {
	names, _ := s.Parameter("dpa_libraries")
	if names == "" {
		return nil
	}
	files, err := s.VMD().FS()
	if err != nil {
		return err
	}
	libraries, err := dpa.ReadLibraries(files, strings.Split(names, ","))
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
