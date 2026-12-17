// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/NVIDIA/vmctl/devices/nvidia_gpu/model"
	"github.com/NVIDIA/vmctl/pkg/device"
	"github.com/NVIDIA/vmctl/pkg/device/native"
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
	gpu, err := tray.GPU(index)
	if err != nil {
		return err
	}
	fabric := model.NewFabric()
	health := model.NewHealth()
	registers, err := model.NewRegisters(tray, index, fabric, health)
	if err != nil {
		return err
	}
	if err := d.PCI(GB200); err != nil {
		return err
	}
	if err := d.BAR(barSize, registers.Read, func(uint64, uint64, uint32) {}); err != nil {
		return err
	}
	// The guest driver polls the fabric generation; no interrupts.
	if err := d.NoInterrupts(); err != nil {
		return err
	}
	// Each GPU has its own NVLink to the switch tray (FABRIC.md).
	if err := d.UseNetwork(); err != nil {
		return err
	}
	// Fault markers live in the tray's device storage (FAULT.md).
	if err := d.UseFilesystem(); err != nil {
		return err
	}
	fault := newFaultWatch(health, index)
	link := newFabricLink(fabric, gpu.FabricGUID)
	notifier, err := d.OnEvent(link.handle)
	if err != nil {
		return err
	}
	// The identity is constant and the fabric state comes from the switch;
	// a reset GPU asks the switch again. A reset does not clear a fault.
	if err := d.OnReset(func() {
		link.reset()
		notifier.Notify()
	}); err != nil {
		return err
	}
	// The hello worker and the fault watcher stop and resume together.
	var cancels []context.CancelFunc
	var finished []<-chan struct{}
	started := false
	track := func(cancel context.CancelFunc, done <-chan struct{}) {
		if cancel != nil {
			cancels, finished = append(cancels, cancel), append(finished, done)
		}
	}
	stop := func() {
		for i, cancel := range cancels {
			cancel()
			<-finished[i]
		}
		cancels, finished, started = nil, nil, false
	}
	start := func() {
		if !started {
			started = true
			track(link.start(notifier))
			track(fault.start())
		}
	}
	if err := d.Checkpoint(&gpuCheckpoint{link: link, stop: stop, start: start}); err != nil {
		return err
	}
	if err := d.OnClose(func() error {
		stop()
		return nil
	}); err != nil {
		return err
	}
	if err := d.OnAttach(func() error {
		files, err := d.VMD().FS()
		if err != nil {
			return err
		}
		fault.files = files
		cancel, done, err := link.attach(d.VMD(), notifier)
		if err != nil {
			return err
		}
		started = true
		track(cancel, done)
		track(fault.start())
		return nil
	}); err != nil {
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
