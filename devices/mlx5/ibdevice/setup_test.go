// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package ibdevice

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/nvidia-dev/vmctl/devices/mlx5/model"
	"github.com/nvidia-dev/vmctl/pkg/device"
	"github.com/nvidia-dev/vmctl/pkg/device/native"
)

func TestNativeDescriptorUsesIndependentIBPFs(t *testing.T) {
	if err := native.RegisterSetup("mlx5-ib-test", []string{"a", "b"}, Setup); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := native.WriteDescriptor(&output); err != nil {
		t.Fatal(err)
	}
	var descriptor device.Descriptor
	if err := json.Unmarshal(output.Bytes(), &descriptor); err != nil {
		t.Fatal(err)
	}
	if descriptor.ABI != 2 || !descriptor.Filesystem || len(descriptor.Ports) != 2 {
		t.Fatalf("descriptor: %s", output.Bytes())
	}
	a, b := descriptor.Ports["a"], descriptor.Ports["b"]
	if !reflect.DeepEqual(a, b) {
		t.Fatal("cable endpoints declared different hardware")
	}
	if a.PCI.VendorID != 0x15b3 || a.PCI.DeviceID != 0x1017 || a.PCI.ClassID != 0x0207 || !a.DMA || !a.Events || !a.DeferredReady || !a.NoINTx || a.MSIXVectors != model.MSIXVectors || len(a.BARs) != 1 || a.BARs[0] != model.BARSize || a.SRIOV != nil || a.Network || a.PCIROMBytes != 0 {
		t.Fatalf("unexpected IB interface: %+v", a)
	}
	// Metadata construction has no VMD filesystem. Reaching this assertion also
	// proves it did not run the identity worker or require device state.
}
