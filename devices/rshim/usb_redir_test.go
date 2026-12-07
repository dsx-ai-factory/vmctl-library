// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package main

import (
	"bytes"
	"github.com/NVIDIA/vmctl/devices/rshim/model"
	"io"
	"net"
	"testing"
	"time"
)

func TestUSBReportsSharedFIFOFreeSpace(t *testing.T) {
	b := model.NewUSB("usb-test", 8)
	packet := []byte{0x80, 0, 0xc2, 0, 0, 0x13, 0, 0x10, 8, 0}
	for i := 0; i < 1024; i++ {
		reply, err := usbControl(b, packet)
		if err != nil || reply[3] != 0 || le.Uint64(reply[10:]) != uint64(i) {
			t.Fatalf("occupancy after %d words: %x, %v", i, reply, err)
		}
		bulk := make([]byte, 16)
		bulk[0] = 1
		bulk[2] = 8
		reply, err = usbBulk(b, bulk, false)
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

func TestUSBMetadataNegotiation(t *testing.T) {
	for _, caps := range []uint32{0, usbConnectVersion, usbEndpointMaxPacket, usbConnectVersion | usbEndpointMaxPacket, usbBulkLength32} {
		hello := make([]byte, 68)
		le.PutUint32(hello[64:], caps)
		var out bytes.Buffer
		if err := usbHello(&out, hello); err != nil {
			t.Fatal(err)
		}
		if got := le.Uint32(out.Bytes()[12+64:]) & usbBulkLength32; got != caps&usbBulkLength32 {
			t.Fatalf("bulk length capability: got %x for peer %x", got, caps)
		}
		ep, connect := 96, 8
		if caps&usbEndpointMaxPacket != 0 {
			ep = 160
		}
		if caps&usbConnectVersion != 0 {
			connect = 10
		}
		for _, size := range []int{68, 132, ep, connect} {
			hdr := out.Next(12)
			if len(hdr) != 12 || int(le.Uint32(hdr[4:])) != size || len(out.Next(size)) != size {
				t.Fatalf("wrong metadata length for caps %x, expected %d", caps, size)
			}
		}
	}
}

func TestUSBConfigurationRoundTrip(t *testing.T) {
	host, dev := net.Pipe()
	defer host.Close()
	if err := host.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	go func() { defer dev.Close(); _ = serveUSB(dev, model.New("config")) }()
	for _, step := range []struct {
		kind          uint32
		data          []byte
		status, value byte
	}{
		{7, nil, 0, 0}, {6, []byte{1}, 0, 1}, {7, nil, 0, 1}, {6, []byte{2}, 4, 1}, {7, nil, 0, 1}, {6, []byte{0}, 0, 0}, {7, nil, 0, 0},
	} {
		if err := usbReply(host, step.kind, 1, step.data); err != nil {
			t.Fatal(err)
		}
		var packet [14]byte
		if _, err := io.ReadFull(host, packet[:]); err != nil {
			t.Fatal(err)
		}
		if le.Uint32(packet[:]) != 8 || packet[12] != step.status || packet[13] != step.value {
			t.Fatalf("unexpected config reply: %x", packet)
		}
	}
}

func TestUSBWideBulkLength(t *testing.T) {
	b := model.NewUSB("wide", 256)
	const size = 256 * 1024
	packet := make([]byte, 10+size)
	packet[0] = 1
	le.PutUint16(packet[8:], size>>16)
	reply, err := usbBulk(b, packet, true)
	if err != nil || reply[1] != 0 || le.Uint16(reply[2:]) != 0 || le.Uint16(reply[8:]) != size>>16 {
		t.Fatalf("full USB write: %x, %v", reply, err)
	}
	reply, err = usbBulk(b, packet, true)
	if err != nil || reply[1] == 0 || le.Uint16(reply[8:]) != 0 || le.Uint16(reply[2:]) != 0 {
		t.Fatalf("write to full FIFO: %x, %v", reply, err)
	}
}

func TestUSBBootFIFOParameter(t *testing.T) {
	for _, tc := range []struct {
		params map[string]string
		want   int
	}{
		{nil, 8}, {map[string]string{"usb_boot_fifo_kib": "8"}, 8}, {map[string]string{"usb_boot_fifo_kib": "128"}, 128}, {map[string]string{"usb_boot_fifo_kib": "256"}, 256},
	} {
		got, err := usbBootFIFOKiB(tc.params)
		if err != nil || got != tc.want {
			t.Fatalf("%v: got %d, %v", tc.params, got, err)
		}
	}
	for _, text := range []string{"", "0", "7", "257", "1.5", "128KiB"} {
		if _, err := usbBootFIFOKiB(map[string]string{"usb_boot_fifo_kib": text}); err == nil {
			t.Errorf("accepted %q", text)
		}
	}
}
