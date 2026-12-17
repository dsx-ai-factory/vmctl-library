// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package main

import (
	"bytes"
	"encoding/json"
	"github.com/NVIDIA/vmctl/pkg/device/native"
	"testing"
)

func TestSoftwareBoardVPDAndNativePortDeclaration(t *testing.T) {
	mac := [6]byte{2, 0x49, 1, 0, 1, 1}
	data, err := softwareVPD(mac)
	if err != nil || !bytes.Contains(data[:], []byte("VM-BF4-0001")) || !bytes.Contains(data[:], []byte("VM024901000101")) {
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
			VPD    uint32 `json:"pci_vpd_bytes"`
			Vendor uint32 `json:"pci_vendor_bytes"`
		} `json:"ports"`
	}
	if err := json.Unmarshal(output.Bytes(), &descriptor); err != nil {
		t.Fatal(err)
	}
	for _, port := range []string{"host", "host-b", "dpu", "dpu-b"} {
		if descriptor.Ports[port].VPD != 128 || descriptor.Ports[port].Vendor != 24 {
			t.Fatalf("physical port %s has no bounded PCI VPD: %s", port, output.Bytes())
		}
	}
}
