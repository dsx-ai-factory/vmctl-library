// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package main

import (
	"fmt"
	"github.com/NVIDIA/vmctl/pkg/device/native"
	"log"
	"os"
	"slices"
	"strconv"
)

var legacyPorts = []string{"dpu_bmc", "dpu", "compute"}
var hostPorts = []string{"host1", "host2", "host3", "host4", "host5", "host6", "host7", "host8"}

func powerPorts(count string, configured bool) ([]string, error) {
	if !configured {
		return legacyPorts, nil
	}
	n, err := strconv.Atoi(count)
	if err != nil || n < 1 || n > len(hostPorts) {
		return nil, fmt.Errorf("host_count must be between 1 and %d, got %q", len(hostPorts), count)
	}
	return hostPorts[:n], nil
}

func init() {
	if err := native.RegisterSetup("board_power_controller", slices.Concat([]string{"management"}, legacyPorts, hostPorts), setup); err != nil {
		log.Fatal(err)
	}
}
func setup(d *native.Setup) error {
	if d.Port() == "management" {
		ports, err := powerPorts(d.Parameter("host_count"))
		if err != nil {
			return err
		}
		return setupManagement(d, ports)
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
