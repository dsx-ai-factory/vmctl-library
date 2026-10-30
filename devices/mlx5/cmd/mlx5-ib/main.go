// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"log"
	"os"

	"github.com/nvidia-dev/vmctl/devices/mlx5/ibdevice"
	"github.com/nvidia-dev/vmctl/pkg/device/native"
)

func init() {
	if err := native.RegisterSetup("mlx5-ib", []string{"a", "b"}, ibdevice.Setup); err != nil {
		log.Fatal(err)
	}
}

func main() {
	if err := native.WriteDescriptor(os.Stdout); err != nil {
		log.Fatal(err)
	}
}
