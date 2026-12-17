// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package main

import (
	"bytes"
	"encoding/json"
	"github.com/NVIDIA/vmctl/devices/connectx9/model"
	"github.com/NVIDIA/vmctl/pkg/device/native"
	"strings"
	"testing"
)

func TestSoftwareBoardVPDAndNativePortDeclaration(t *testing.T) {
	mac := [6]byte{2, 0x49, 1, 0, 1, 1}
	data, err := softwareVPD(mac)
	if err != nil || !bytes.Contains(data[:], []byte("VM-CX9-0001")) || !bytes.Contains(data[:], []byte("VM024901000101")) {
		t.Fatalf("software VPD identity: %x %v", data, err)
	}
	again, err := softwareVPD(mac)
	if err != nil || again != data {
		t.Fatal("identity is unstable")
	}
	mac[5]++
	other, err := softwareVPD(mac)
	if err != nil || other == data {
		t.Fatal("different board identity aliased")
	}
	var output bytes.Buffer
	if err := native.WriteDescriptor(&output); err != nil {
		t.Fatal(err)
	}
	var descriptor struct {
		Ports map[string]struct {
			BARs       []uint64 `json:"bars"`
			BAR64Mask  uint32   `json:"bar64_mask"`
			Checkpoint bool     `json:"checkpoint"`
			VPD        uint32   `json:"pci_vpd_bytes"`
			Vendor     uint32   `json:"pci_vendor_bytes"`
		} `json:"ports"`
	}
	if err := json.Unmarshal(output.Bytes(), &descriptor); err != nil {
		t.Fatal(err)
	}
	for _, port := range []string{"host", "host1", "host2", "host3", "ecpf", "ecpf1", "ecpf2", "ecpf3"} {
		p := descriptor.Ports[port]
		if !p.Checkpoint {
			t.Fatalf("checkpoint support missing on %s", port)
		}
		if strings.HasPrefix(port, "ecpf") && (len(p.BARs) != 4 || p.BARs[2] != model.SFBARSize || p.BARs[3] != 0 || p.BAR64Mask != 4) {
			t.Fatalf("SF aperture must be 64-bit on %s: %+v", port, p)
		}
		if descriptor.Ports[port].VPD != 128 || descriptor.Ports[port].Vendor != 24 {
			t.Fatalf("physical port %s has no bounded PCI VPD: %s", port, output.Bytes())
		}
	}
}
