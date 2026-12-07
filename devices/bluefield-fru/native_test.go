// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/NVIDIA/vmctl/internal/clients/godevice"
	"github.com/NVIDIA/vmctl/internal/subprocess"
	"github.com/NVIDIA/vmctl/pkg/device"
	"github.com/NVIDIA/vmctl/pkg/device/native"
)

func TestDescriptor(t *testing.T) {
	var output bytes.Buffer
	if err := native.WriteDescriptor(&output); err != nil {
		t.Fatal(err)
	}
	var descriptor device.Descriptor
	if err := json.Unmarshal(output.Bytes(), &descriptor); err != nil {
		t.Fatal(err)
	}
	if descriptor.ABI != 2 || descriptor.Name != "bluefield-fru" || len(descriptor.Ports) != 2 {
		t.Fatalf("unexpected descriptor: %+v", descriptor)
	}
	for port, want := range map[string]device.I2CTarget{"fru": {Bus: 2, Address: 0x50}, "ipmb": {Bus: 9, Address: 0x30}} {
		actual := descriptor.Ports[port]
		if actual.I2C == nil || *actual.I2C != want {
			t.Fatalf("%s target = %+v; want %+v", port, actual.I2C, want)
		}
		if err := device.ValidatePort(actual); err != nil {
			t.Fatal(err)
		}
	}
}

func TestNativeLibraryTransactions(t *testing.T) {
	dir := t.TempDir()
	library := filepath.Join(dir, "device.so")
	source, err := filepath.Abs(".")
	if err != nil {
		t.Fatal(err)
	}
	if err := godevice.Build(t.Context(), source, library); err != nil {
		t.Fatal(err)
	}
	writeConfig := func(name, port string, bus, address uint8, parameters map[string]string) string {
		t.Helper()
		config := struct {
			Port       string              `json:"port"`
			Interface  device.PCIInterface `json:"interface"`
			Parameters map[string]string   `json:"parameters"`
		}{port, device.PCIInterface{I2C: &device.I2CTarget{Bus: bus, Address: address}}, parameters}
		data, err := json.Marshal(config)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, name+".json")
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	params := map[string]string{"serial_number": "VMCTL-FRU-01", "pf0_mac": "02:00:00:02:00:02", "management_mac": "02:00:00:02:00:01"}
	fru := writeConfig("fru", "fru", 2, 0x50, params)
	ipmb := writeConfig("ipmb", "ipmb", 9, 0x30, params)
	invalid := writeConfig("missing-pf0-mac", "ipmb", 9, 0x30, map[string]string{})
	driver := filepath.Join(dir, "driver")
	if err := subprocess.Run(t.Context(), subprocess.Spec{Operation: "compile BlueField FRU ABI checks", Executable: "cc", Arguments: []string{"-Wall", "-Wextra", "-Werror", "-o", driver, "testdata/native-check.c", "-ldl"}, CaptureOutput: true}); err != nil {
		t.Fatal(err)
	}
	if err := subprocess.Run(t.Context(), subprocess.Spec{Operation: "exercise BlueField FRU ABI", Executable: driver, Arguments: []string{library, fru, ipmb, invalid}, CaptureOutput: true}); err != nil {
		t.Fatal(err)
	}
}
