// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package main

import (
	"github.com/NVIDIA/vmctl/devices/rshim/model"
	"testing"
)

func TestUSBReportsSharedFIFOFreeSpace(t *testing.T) {
	b := model.New("usb-test")
	packet := []byte{0x80, 0, 0xc2, 0, 0, 0x13, 0, 0x10, 8, 0}
	for i := 0; i < model.BootWords; i++ {
		reply, err := usbControl(b, packet)
		if err != nil || reply[3] != 0 || le.Uint64(reply[10:]) != uint64(1024-model.BootWords+i) {
			t.Fatalf("occupancy after %d words: %x, %v", i, reply, err)
		}
		bulk := make([]byte, 16)
		bulk[0] = 1
		bulk[2] = 8
		reply, err = usbBulk(b, bulk)
		if err != nil || reply[1] != 0 || le.Uint16(reply[2:]) != 8 {
			t.Fatalf("bulk: %x, %v", reply, err)
		}
	}
	reply, err := usbControl(b, packet)
	if err != nil || le.Uint64(reply[10:]) != 1024 {
		t.Fatalf("full: %x, %v", reply, err)
	}
}

func TestUSBResetUsesLifecycleConsumer(t *testing.T) {
	b := model.New("usb-reset")
	p := make([]byte, 18)
	p[2] = 0x42
	le.PutUint16(p[4:], 0x1300)
	le.PutUint16(p[6:], uint16(model.ResetControl))
	le.PutUint16(p[8:], 8)
	le.PutUint64(p[10:], model.ResetKey)
	reply, err := usbControl(b, p)
	if err != nil || reply[3] == 0 {
		t.Fatalf("reset without consumer: %x, %v", reply, err)
	}
	b.EnableReset()
	reply, err = usbControl(b, p)
	if err != nil || reply[3] != 0 {
		t.Fatalf("reset with consumer: %x, %v", reply, err)
	}
	if _, ok := b.TakeReset(); !ok {
		t.Fatal("model did not receive reset")
	}
}
