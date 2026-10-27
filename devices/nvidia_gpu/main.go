// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"log"
	"os"

	"github.com/nvidia-dev/vmctl/devices/nvidia_gpu/model"
	"github.com/nvidia-dev/vmctl/pkg/device"
	"github.com/nvidia-dev/vmctl/pkg/device/native"
)

// GB200 is the identity of a GB200 GPU: NVIDIA's vendor ID, the GB200 device
// ID and the 3D controller class that Grace Blackwell GPUs report.
var GB200 = device.PCIIdentity{VendorID: 0x10de, DeviceID: 0x2941, ClassID: 0x0302, Revision: 0xa1}

// barSize matches the 16 MiB register BAR0 of a real GB200.
const barSize = 16 << 20

var ports = []string{"gpu0", "gpu1", "gpu2", "gpu3"}

func init() {
	if err := native.RegisterSetup("nvidia_gpu", ports, setup); err != nil {
		log.Fatal(err)
	}
}

func setup(d *native.Setup) error {
	index, err := portIndex(d.Port())
	if err != nil {
		return err
	}
	tray, err := model.ParseTray(d.Parameter)
	if err != nil {
		return err
	}
	registers, err := model.NewRegisters(tray, index)
	if err != nil {
		return err
	}
	if err := d.PCI(GB200); err != nil {
		return err
	}
	if err := d.BAR(barSize, registers.Read, func(uint64, uint64, uint32) {}); err != nil {
		return err
	}
	if err := d.NoInterrupts(); err != nil {
		return err
	}
	// The register block is constant, so a function reset has nothing to clear.
	if err := d.OnReset(func() {}); err != nil {
		return err
	}
	return d.Attach()
}

func portIndex(port string) (uint32, error) {
	for i, name := range ports {
		if name == port {
			return uint32(i), nil
		}
	}
	return 0, fmt.Errorf("unknown GPU port\n  expected: one of %v\n  actual: %q", ports, port)
}

func main() {
	if err := native.WriteDescriptor(os.Stdout); err != nil {
		log.Fatal(err)
	}
}
