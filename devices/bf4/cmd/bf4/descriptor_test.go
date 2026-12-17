// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package main

import (
	"bytes"
	"encoding/json"
	"github.com/NVIDIA/vmctl/devices/bf4/model"
	"github.com/NVIDIA/vmctl/pkg/device/native"
	"testing"
)

func TestBF4NativeRolesAndSFApertures(t *testing.T) {
	var output bytes.Buffer
	if err := native.WriteDescriptor(&output); err != nil {
		t.Fatal(err)
	}
	var d struct {
		Name  string `json:"name"`
		Ports map[string]struct {
			PCI         map[string]uint32 `json:"pci"`
			BARs        []uint64          `json:"bars"`
			DMA         bool              `json:"dma"`
			MSIXVectors uint32            `json:"msix_vectors"`
			Checkpoint  bool              `json:"checkpoint"`
			PCIROMBytes uint64            `json:"pci_rom_bytes"`
		} `json:"ports"`
	}
	if err := json.Unmarshal(output.Bytes(), &d); err != nil {
		t.Fatal(err)
	}
	if d.Name != "bf4" || len(d.Ports) != 4 {
		t.Fatalf("descriptor %s", output.Bytes())
	}
	for _, name := range []string{"host", "host-b", "dpu", "dpu-b"} {
		p, ok := d.Ports[name]
		if !ok || p.PCI["vendor_id"] != 0x15b3 || p.PCI["device_id"] != model.PCIDeviceID || !p.DMA || p.MSIXVectors != model.MSIXVectors {
			t.Fatalf("bad role %s: %+v", name, p)
		}
		if !p.Checkpoint {
			t.Fatalf("checkpoint support missing on %s", name)
		}
		if (p.PCIROMBytes != 0) != (name == "host") {
			t.Fatalf("ROM must be present on primary host only: %s: %+v", name, p)
		}
		want := 1
		if name == "dpu" || name == "dpu-b" {
			want = 4
		}
		if len(p.BARs) != want || want == 4 && (p.BARs[2] != model.SFBARSize || p.BARs[3] != 0) {
			t.Fatalf("bad aperture %s: %v", name, p.BARs)
		}
	}
}
