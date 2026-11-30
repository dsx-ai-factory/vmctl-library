// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package main

import (
	"log"
	"os"

	"github.com/NVIDIA/vmctl/devices/mlx5/ibdevice"
	"github.com/NVIDIA/vmctl/pkg/device/native"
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
