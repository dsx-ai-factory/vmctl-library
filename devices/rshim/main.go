// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"errors"
	"log"
	"net"
	"os"
	"sync/atomic"

	"github.com/NVIDIA/vmctl/devices/rshim/endpoint"
	"github.com/NVIDIA/vmctl/devices/rshim/frontend"
	"github.com/NVIDIA/vmctl/devices/rshim/model"
	"github.com/NVIDIA/vmctl/internal/diagnostic"
	"github.com/NVIDIA/vmctl/pkg/device"
	"github.com/NVIDIA/vmctl/pkg/device/native"
)

func init() {
	if err := native.RegisterSetup("rshim", []string{"host", "chip"}, setup); err != nil {
		log.Fatal(err)
	}
}

// The chip attachment binds daemon-owned lifecycle authority; the host function
// transports serial and Ethernet through bounded worker queues.
func setup(d *native.Setup) error {
	if d.Port() == "chip" {
		if err := d.ControlPower(); err != nil {
			return err
		}
		if err := d.ControlConsole(); err != nil {
			return err
		}
		return d.AttachChip()
	}
	board := model.New("rshim/" + d.Port())
	f := frontend.New(board)
	// bfb-install excludes DMA controllers (0801) when counting sibling NIC
	// ports. Advertising a generic system peripheral makes RShim a false PF.
	if err := d.PCI(device.PCIIdentity{VendorID: model.VendorID, DeviceID: model.DeviceID, ClassID: 0x0801}); err != nil {
		return err
	}
	if err := d.BAR(model.BARSize, f.Read, f.Write); err != nil {
		return err
	}
	if err := d.EnableDMA(); err != nil {
		return err
	}
	memory, err := d.Host().Memory()
	if err != nil {
		return err
	}
	f.SetDMA(memory)
	if err := d.PCIVendorCapability(model.DMACapabilityBytes, frontend.ReadDMACapability, nil); err != nil {
		return err
	}
	if err := d.NoInterrupts(); err != nil {
		return err
	}
	notifier, err := d.OnEvent(f.Events)
	if err != nil {
		return err
	}
	f.SetNotifier(notifier)
	if err := d.UseNetwork(); err != nil {
		return err
	}
	if err := d.UseFilesystem(); err != nil {
		return err
	}
	stream := &endpoint.StreamState{}
	activeBoot := &atomic.Bool{}
	var cancel context.CancelFunc
	var done chan struct{}
	var closeUSB func()
	stop := func() {
		if cancel != nil {
			cancel()
			if closeUSB != nil {
				closeUSB()
				closeUSB = nil
			}
			<-done
			cancel = nil
		}
	}
	if err := d.OnClose(func() error { stop(); return nil }); err != nil {
		return err
	}
	openNetwork := attachmentNetwork(d.VMD(), notifier)
	start := func() error {
		if cancel != nil {
			return nil
		}
		storage, err := d.VMD().FS()
		if err != nil {
			return err
		}
		uplink, err := openNetwork()
		if err != nil {
			return err
		}
		macText := "02:00:00:00:00:01"
		if value, ok := d.Parameter("peer_mac"); ok {
			macText = value
		}
		mac, err := net.ParseMAC(macText)
		if err != nil || len(mac) != 6 || mac[0]&1 != 0 {
			return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "RShim peer_mac must be a unicast Ethernet address", Cause: err}
		}
		var peerMAC [6]byte
		copy(peerMAC[:], mac)
		var ctx context.Context
		ctx, cancel = context.WithCancel(context.Background()) // #nosec G118 -- OnClose owns cancellation and waits for this attachment's worker before teardown.
		if value, ok := d.Parameter("usb_redirection"); ok && value == "true" {
			closeUSB, err = startUSB(ctx, board)
			if err != nil {
				cancel()
				cancel = nil
				return err
			}
		}
		done = make(chan struct{})
		go func() {
			defer close(done)
			power, err := d.VMD().Chip(ctx, "chip")
			if err == nil {
				chip, ok := power.(device.ChipControl)
				if !ok {
					err = &diagnostic.Error{Code: diagnostic.CodeUnavailable, Summary: "RShim chip lifecycle services are unavailable"}
				} else {
					transport := endpoint.Transport{BootActive: activeBoot, State: stream, Board: board, Network: uplink, MAC: peerMAC, FS: storage, Warn: func(err error) { log.Printf("rshim: %v", err) }}
					err = transport.Control(ctx, chip)
				}
			}
			if err != nil && !errors.Is(err, context.Canceled) {
				f.Fail(err)
			}
		}()
		return nil
	}
	if err := d.Checkpoint(&rshimCheckpoint{activeBoot: activeBoot, board: board, frontend: f, stream: stream, start: start, stop: stop}); err != nil {
		return err
	}
	if err := d.OnAttach(start); err != nil {
		return err
	}
	// A PCI function reset must not fabricate a DPU reboot or erase the
	// board's scratchpads. Actual DPU resets require a lifecycle consumer.
	if err := d.OnReset(f.ResetDMA); err != nil {
		return err
	}
	return d.Attach()
}

func main() {
	if err := native.WriteDescriptor(os.Stdout); err != nil {
		log.Fatal(err)
	}
}
