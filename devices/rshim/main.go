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

	"github.com/NVIDIA/vmctl/devices/rshim/bootstream"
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

// Device parameters are strings in the stack schema.
func boolParameter(d *native.Setup, name string, fallback bool) (bool, error) {
	value, present := d.Parameter(name)
	if !present {
		return fallback, nil
	}
	switch value {
	case "true":
		return true, nil
	case "false":
		return false, nil
	default:
		return false, &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "RShim parameter " + name + " must be true or false"}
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
	if err := d.USBEndpointWhen("usb_only"); err != nil {
		return err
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
	// Keep the package descriptor stable. Only enabled instances acquire the
	// memory handle and return the DMA protocol signature to PCI discovery.
	dmaEnabled, err := boolParameter(d, "dma_write_enabled", true)
	if err != nil {
		return err
	}
	if dmaEnabled {
		memory, err := d.Host().Memory()
		if err != nil {
			return err
		}
		f.SetDMA(memory)
	}
	if err := d.PCIVendorCapability(model.DMACapabilityBytes, f.ReadDMACapability, nil); err != nil {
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
	defaultConfig, err := rshimDefaultConfig(d.Parameter("default_config"))
	if err != nil {
		return err
	}
	stream := &endpoint.StreamState{}
	activeBoot := &atomic.Bool{}
	var cancel context.CancelFunc
	var done chan struct{}
	stop := func() {
		if cancel != nil {
			cancel()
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
		peerMAC, err := rshimPeerMAC(d.Parameter("peer_mac"))
		if err != nil {
			return err
		}
		var ctx context.Context
		ctx, cancel = context.WithCancel(context.Background()) // #nosec G118 -- OnClose owns cancellation and waits for this attachment's worker before teardown.
		done = make(chan struct{})
		go func() {
			defer close(done)
			transport := endpoint.Transport{BootActive: activeBoot, State: stream, Board: board, Network: uplink, MAC: peerMAC, FS: storage, DefaultConfig: defaultConfig, Warn: func(err error) { log.Printf("rshim: %v", err) }}
			err := controlChip(ctx, d.VMD(), transport)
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

func rshimPeerMAC(text string, present bool) ([6]byte, error) {
	var address [6]byte
	if !present {
		text = "02:00:00:00:00:01"
	}
	mac, err := net.ParseMAC(text)
	if err != nil || len(mac) != 6 || mac[0]&1 != 0 {
		return address, &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "RShim peer_mac must be a unicast Ethernet address", Cause: err}
	}
	copy(address[:], mac)
	return address, nil
}

// rshimDefaultConfig validates the bf.cfg text used when a boot stream carries
// none. The text is opaque guest data, so the diagnostic never repeats it.
func rshimDefaultConfig(text string, present bool) ([]byte, error) {
	if !present || text == "" {
		return nil, nil
	}
	config := []byte(text)
	if err := bootstream.ValidateConfig(config); err != nil {
		return nil, &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "RShim default_config must be bf.cfg text of at most 1 MiB", Cause: err}
	}
	return config, nil
}

func controlChip(ctx context.Context, vmd device.VMD, t endpoint.Transport) error {
	power, err := vmd.Chip(ctx, "chip")
	if err != nil {
		return err
	}
	chip, ok := power.(device.ChipControl)
	if !ok {
		return &diagnostic.Error{Code: diagnostic.CodeUnavailable, Summary: "RShim chip lifecycle services are unavailable"}
	}
	return t.Control(ctx, chip)
}

func main() {
	if err := native.WriteDescriptor(os.Stdout); err != nil {
		log.Fatal(err)
	}
}
