// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: MIT
package main

import (
	"github.com/NVIDIA/vmctl/pkg/device/native"
	"log"
	"os"
)

func init() {
	if err := native.RegisterSetup("board_power_controller", []string{"management", "compute", "dpu", "dpu_bmc"}, setup); err != nil {
		log.Fatal(err)
	}
}
func setup(d *native.Setup) error {
	if d.Port() == "management" {
		return setupManagement(d)
	}
	if err := d.ControlPower(); err != nil {
		return err
	}
	return d.AttachChip()
}
func main() {
	if err := native.WriteDescriptor(os.Stdout); err != nil {
		log.Fatal(err)
	}
}
