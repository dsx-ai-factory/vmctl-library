// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/NVIDIA/vmctl/internal/diagnostic"
	"github.com/NVIDIA/vmctl/pkg/device"
	"github.com/NVIDIA/vmctl/pkg/device/native"
)

func TestDiscoveryDescriptor(t *testing.T) {
	var data bytes.Buffer
	if err := native.WriteDescriptor(&data); err != nil {
		t.Fatal(err)
	}
	var got device.Descriptor
	if err := json.Unmarshal(data.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	want := device.Descriptor{ABI: 2, Name: "rshim", Filesystem: true, Ports: map[string]device.PCIInterface{
		"chip": {Chip: true, PowerControl: true, ConsoleControl: true},
		"host": {USBEndpoint: true, USBParameter: "usb_only", Checkpoint: true, PCI: device.PCIIdentity{VendorID: 0x15b3, DeviceID: 0xc2d4, ClassID: 0x0801}, BARs: []uint64{8 << 20}, NoINTx: true, Events: true, Network: true, DMA: true, PCIVendorBytes: 32},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("descriptor = %s", data.Bytes())
	}
}

// The PCI and USB attachments both read default_config through this function.
func TestDefaultConfigParameter(t *testing.T) {
	for _, tc := range []struct {
		text    string
		present bool
	}{{"", false}, {"", true}} {
		if got, err := rshimDefaultConfig(tc.text, tc.present); err != nil || got != nil {
			t.Fatalf("%q present=%v: %q %v", tc.text, tc.present, got, err)
		}
	}
	text := "# comment\r\n\tNAME='résumé'\nTOKEN='$(never-on-host)'\n"
	if got, err := rshimDefaultConfig(text, true); err != nil || string(got) != text {
		t.Fatalf("valid default: %q %v", got, err)
	}
	secret := "guest-only-text"
	for name, text := range map[string]string{
		"oversize":     strings.Repeat(secret, 1<<20/len(secret)+1),
		"invalid utf8": secret + "\xff",
		"nul":          secret + "\x00",
		"escape":       secret + "\x1b[0m",
		"delete":       secret + "\x7f",
	} {
		got, err := rshimDefaultConfig(text, true)
		var detail *diagnostic.Error
		if got != nil || !errors.As(err, &detail) || detail.Code != diagnostic.CodeInvalidInput {
			t.Fatalf("%s: %v", name, err)
		}
		if strings.Contains(err.Error(), secret) {
			t.Fatalf("%s: diagnostic repeats the configuration", name)
		}
	}
}
