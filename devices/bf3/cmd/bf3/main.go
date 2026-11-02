// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"github.com/nvidia-dev/vmctl/devices/bf3"
	"github.com/nvidia-dev/vmctl/devices/bf3/internal/optionrom"
	"github.com/nvidia-dev/vmctl/pkg/device/native"
	"log"
	"os"
)

func init() {
	if err := native.RegisterSetup("bf3", []string{"host", "dpu", "dpu-b"}, setup); err != nil {
		log.Fatal(err)
	}
}
func main() {
	if err := native.WriteDescriptor(os.Stdout); err != nil {
		log.Fatal(err)
	}
}

func setup(s *native.Setup) error {
	if err := optionrom.Attach(s); err != nil {
		return err
	}
	return bf3.Setup(s)
}
