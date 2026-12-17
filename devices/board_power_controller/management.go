// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"sync"

	"github.com/NVIDIA/vmctl/internal/diagnostic"
	"github.com/NVIDIA/vmctl/pkg/device"
	"github.com/NVIDIA/vmctl/pkg/device/native"
)

// BAR0 is a single 32-bit register. Writes request a level; reads return the
// last acknowledged level (unknown=0, off=1, on=2, busy=3, failed=4).
const (
	railUnknown uint32 = iota
	railOff
	railOn
	railBusy
	railFailed
)

// Commands are distinct from reported levels. Repeated cycles are meaningful.
const (
	boardCycle            uint32 = 5
	prepareHostReset      uint32 = 6
	cycleFailedHostBooted uint32 = 7
)

func applyRequest(ctx context.Context, vmd device.VMD, command uint32, ports []string) (uint32, error) {
	if err := validateBindings(ctx, vmd, ports); err != nil {
		return railFailed, err
	}
	switch command {
	case boardCycle:
		// The management host is the last rail: first off and last on.
		last := len(ports) - 1
		hostOff := setBoardPower(ctx, vmd, railOff, ports[last:])
		auxOff := setBoardPower(ctx, vmd, railOff, ports[:last])
		on := setBoardPower(ctx, vmd, railOn, ports)
		if hostOff == nil && on == nil && auxOff != nil {
			return cycleFailedHostBooted, auxOff
		}
		return railOn, errors.Join(hostOff, auxOff, on)
	case prepareHostReset:
		return prepareHostReset, setBoardPower(ctx, vmd, railOn, ports[:len(ports)-1])
	default:
		return command, setBoardPower(ctx, vmd, command, ports)
	}
}

type boardRegister struct {
	mu      sync.Mutex
	status  uint32
	request chan uint32
}

func (r *boardRegister) read(offset uint64, size uint32) uint64 {
	if offset != 0 || size != 4 {
		return 0
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return uint64(r.status)
}

func (r *boardRegister) write(offset, value uint64, size uint32) {
	if offset != 0 || size != 4 || (value != uint64(railOff) && value != uint64(railOn) && value != uint64(boardCycle) && value != uint64(prepareHostReset)) {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	// Another power path can change a rail after the last acknowledgement.
	if r.status == railBusy {
		return
	}
	r.status = railBusy
	r.request <- uint32(value)
}

func setBoardPower(ctx context.Context, vmd device.VMD, level uint32, ports []string) error {
	if level == railOff {
		ports = slices.Clone(ports)
		slices.Reverse(ports)
	}
	var rails []device.ChipPowerController
	for _, port := range ports {
		h, err := vmd.Chip(ctx, port)
		if err != nil {
			return err
		}
		rail, ok := h.(device.ChipPowerController)
		if !ok {
			return fmt.Errorf("port %s lacks power control", port)
		}
		rails = append(rails, rail)
	}
	var failures []error
	for i, rail := range rails {
		if err := ctx.Err(); err != nil {
			return errors.Join(append(failures, err)...)
		}
		if level == railOn {
			if err := rail.EnsureOn(ctx); err != nil {
				return fmt.Errorf("power on %s: %w", ports[i], err)
			}
		} else if err := rail.PowerOff(ctx); err != nil {
			failures = append(failures, fmt.Errorf("power off %s: %w", ports[i], err))
		}
	}
	return errors.Join(failures...)
}

// A chip handle can exist for an unbound port. A state read checks the
// actual machine binding without changing power, including on stopped VMs.
func validateBindings(ctx context.Context, vmd device.VMD, ports []string) error {
	for _, port := range slices.Concat(legacyPorts, hostPorts) {
		handle, err := vmd.Chip(ctx, port)
		if err == nil {
			rail, ok := handle.(device.ChipPowerController)
			if !ok {
				return fmt.Errorf("port %s lacks power control", port)
			}
			_, err = rail.State(ctx)
		}
		if slices.Contains(ports, port) {
			if err != nil {
				return fmt.Errorf("required board port %s: %w", port, err)
			}
		} else if err == nil {
			return fmt.Errorf("unexpected board binding on %s", port)
		} else if !diagnostic.IsCode(err, diagnostic.CodePermission) {
			return fmt.Errorf("inspect board port %s: %w", port, err)
		}
	}
	return nil
}

func setupManagement(d *native.Setup, ports []string) error {
	if err := d.PCI(device.PCIIdentity{VendorID: 0x1234, DeviceID: 0x11f2, ClassID: 0x0880, Revision: 1}); err != nil {
		return err
	}
	r := &boardRegister{request: make(chan uint32, 1)}
	if err := d.BAR(4096, r.read, r.write); err != nil {
		return err
	}
	if err := d.NoInterrupts(); err != nil {
		return err
	}
	if err := d.OnReset(func() {}); err != nil {
		return err
	}
	var cancel context.CancelFunc
	var done chan struct{}
	if err := d.OnAttach(func() error {
		ctx, stop := context.WithCancel(context.Background())
		cancel = stop
		done = make(chan struct{})
		go func() {
			defer close(done)
			for {
				select {
				case <-ctx.Done():
					return
				case level := <-r.request:
					status, err := applyRequest(ctx, d.VMD(), level, ports)
					if err != nil {
						if status != cycleFailedHostBooted {
							status = railFailed
						}
						log.Printf("board power: %v", err)
					}
					r.mu.Lock()
					r.status = status
					r.mu.Unlock()
				}
			}
		}()
		return nil
	}); err != nil {
		return err
	}
	if err := d.OnClose(func() error {
		if cancel != nil {
			cancel()
			<-done
		}
		return nil
	}); err != nil {
		return err
	}
	return d.Attach()
}
