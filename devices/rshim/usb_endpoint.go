// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package main

// #include <stdint.h>
import "C"

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"runtime/cgo"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/NVIDIA/vmctl/devices/rshim/endpoint"
	"github.com/NVIDIA/vmctl/devices/rshim/model"
	"github.com/NVIDIA/vmctl/pkg/device"
	"github.com/NVIDIA/vmctl/pkg/device/native"
)

type usbEndpoint struct {
	cancel   context.CancelFunc
	workers  sync.WaitGroup
	services io.Closer
}

// The RShim transport polls the TAP queues while it services TMFIFO.
type usbNetworkNotifier struct{}

func (usbNetworkNotifier) Notify() {}

// Stock BF3 firmware assumes an 8 KiB FIFO when interpreting occupancy.
func usbBootFIFOKiB(parameters map[string]string) (int, error) {
	value, present := parameters["usb_boot_fifo_kib"]
	if !present {
		return 8, nil
	}
	size, err := strconv.Atoi(value)
	if err != nil || size < 8 || size > 256 {
		return 0, fmt.Errorf("usb_boot_fifo_kib must be an integer from 8 to 256 KiB, got %q", value)
	}
	return size, nil
}

func openUSBEndpoint(config, socket string) (*usbEndpoint, error) {
	ctx, cancel := context.WithCancel(context.Background())
	ep := &usbEndpoint{cancel: cancel}
	services, err := native.OpenUSBServices(config, func(port string, _ device.Peers, vmd device.VMD, parameters map[string]string) error {
		if port != "host" {
			return errors.New("USB RShim requires the host port")
		}
		if value, present := parameters["usb_redirection"]; present && value != "true" {
			return errors.New("USB RShim requires USB; remove the legacy usb_redirection parameter")
		}
		fifoKiB, err := usbBootFIFOKiB(parameters)
		if err != nil {
			return err
		}
		storage, err := vmd.FS()
		if err != nil {
			return err
		}
		uplink, err := attachmentNetwork(vmd, usbNetworkNotifier{})()
		if err != nil {
			return err
		}
		text, present := parameters["peer_mac"]
		mac, err := rshimPeerMAC(text, present)
		if err != nil {
			return err
		}
		defaultConfig, err := rshimDefaultConfig(parameters["default_config"], true)
		if err != nil {
			return err
		}
		conn, err := net.Dial("unix", socket)
		if err != nil {
			return fmt.Errorf("connect USB redirection: %w", err)
		}
		board := model.NewUSB("rshim/host", fifoKiB)
		t := endpoint.Transport{Board: board, Network: uplink, MAC: mac, FS: storage, DefaultConfig: defaultConfig, State: &endpoint.StreamState{}, BootActive: &atomic.Bool{}, Warn: func(err error) { log.Printf("rshim: %v", err) }}
		ep.workers.Go(func() {
			superviseUSBController(ctx, func() error { return controlChip(ctx, vmd, t) })
		})
		ep.workers.Go(func() { serveUSBConnections(ctx, socket, conn, board) })
		return nil
	})
	if err != nil {
		cancel()
		return nil, err
	}
	ep.services = services
	return ep, nil
}

// Reacquire the chip on each attempt. Keep the board and its pending requests
// alive across controller outages, including a missing peer at startup.
func superviseUSBController(ctx context.Context, run func() error) {
	for ctx.Err() == nil {
		err := run()
		if ctx.Err() != nil {
			return
		}
		log.Printf("rshim USB controller stopped (%v); retrying", err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}

func serveUSBConnections(ctx context.Context, path string, conn net.Conn, b *model.Board) {
	for {
		if conn != nil {
			active := conn
			stop := context.AfterFunc(ctx, func() { active.Close() })
			err := serveUSB(active, b)
			stop()
			active.Close()
			if ctx.Err() == nil && err != nil && !errors.Is(err, io.EOF) {
				log.Printf("RShim USB: %v", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(250 * time.Millisecond):
		}
		conn, _ = (&net.Dialer{}).DialContext(ctx, "unix", path)
	}
}

func (e *usbEndpoint) Close() error { e.cancel(); e.workers.Wait(); return e.services.Close() }

//export VMDeviceOpenUSB1
func VMDeviceOpenUSB1(config, socket, message *C.char, capacity C.uint32_t) C.uint64_t {
	ep, err := openUSBEndpoint(C.GoString(config), C.GoString(socket))
	if err != nil {
		if capacity > 0 {
			buf := unsafe.Slice((*byte)(unsafe.Pointer(message)), int(capacity))
			n := copy(buf[:len(buf)-1], err.Error())
			buf[n] = 0
		}
		return 0
	}
	return C.uint64_t(cgo.NewHandle(ep))
}

//export VMDeviceCloseUSB1
func VMDeviceCloseUSB1(handle C.uint64_t) {
	h := cgo.Handle(handle)
	if err := h.Value().(*usbEndpoint).Close(); err != nil {
		log.Printf("RShim USB shutdown: %v", err)
	}
	h.Delete()
}
