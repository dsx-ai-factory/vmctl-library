// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"fmt"
	"github.com/NVIDIA/vmctl/devices/nvidia_gpu/model"
	"strings"
	"testing"
)

func TestInventoryUsesDeviceIdentities(t *testing.T) {
	tray := model.Tray{ChassisSerial: "1822725100777", SlotNumber: 22, TrayIndex: 12, HostID: 2}
	node, err := inventory(tray, "02:72:01:00:01:01,02:72:01:00:02:01,02:72:01:00:03:01,02:72:01:00:04:01")
	if err != nil {
		t.Fatal(err)
	}
	for index, got := range node.GPUs {
		gpu, err := tray.GPU(uint32(index))
		if err != nil {
			t.Fatal(err)
		}
		if got.UID != fmt.Sprintf("0x%016x", gpu.FabricGUID) || got.ModuleID != gpu.ModuleID || got.LinkMAC != fmt.Sprintf("02:72:01:00:%02d:01", index+1) {
			t.Fatalf("GPU %d: %+v", index, got)
		}
	}
}

func TestRetiredGuestCommandsAreRejected(t *testing.T) {
	for _, args := range [][]string{{"profile", "--base", "unused", "--output", "unused"}, {"overrides", "--output", "unused"}} {
		if _, ok := run(args, &bytes.Buffer{}).(usageError); !ok {
			t.Fatalf("retired command %q must return usage", args)
		}
	}
}

func TestInventoryDefaultsAndOutput(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{"inventory"}, &out); err != nil {
		t.Fatal(err)
	}
	tray, err := model.ParseTray(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	var want strings.Builder
	fmt.Fprintf(&want, "{\n  \"chassis_serial\": \"NVSIMCHASSIS0\",\n  \"slot_number\": 1,\n  \"tray_index\": 0,\n  \"host_id\": 1,\n  \"gpus\": [\n")
	for index := uint32(0); index < model.GPUs; index++ {
		gpu, err := tray.GPU(index)
		if err != nil {
			t.Fatal(err)
		}
		separator := ","
		if index == model.GPUs-1 {
			separator = ""
		}
		fmt.Fprintf(&want, "    {\n      \"uid\": \"0x%016x\",\n      \"module_id\": %d\n    }%s\n", gpu.FabricGUID, gpu.ModuleID, separator)
	}
	want.WriteString("  ]\n}\n")
	if out.String() != want.String() {
		t.Fatalf("inventory output:\n%s\nwant:\n%s", out.String(), want.String())
	}
}

func TestUsage(t *testing.T) {
	for _, args := range [][]string{nil, {"bogus"}, {"profile"}, {"profile", "--base", "b"}, {"overrides"}, {"inventory", "extra"}} {
		err := run(args, &bytes.Buffer{})
		if _, ok := err.(usageError); !ok {
			t.Fatalf("run(%q) error = %v, want usage", args, err)
		}
	}
	for _, tt := range []struct{ macs, want string }{
		{"02:72:01:00:01:01", "invalid GPU link MACs\n  expected: 4 MACs, one per GPU in module order\n  actual: \"02:72:01:00:01:01\""},
		{"02:72:01:00:01:01,bad,02:72:01:00:03:01,02:72:01:00:04:01", "invalid GPU link MAC\n  GPU module id: 2\n  actual: \"bad\""},
	} {
		if err := run([]string{"inventory", "--link-macs", tt.macs}, &bytes.Buffer{}); err == nil || err.Error() != tt.want {
			t.Fatalf("inventory --link-macs %q error = %v, want %q", tt.macs, err, tt.want)
		}
	}
	err := run([]string{"inventory", "--slot-number", "300"}, &bytes.Buffer{})
	want := "invalid GPU tray parameter\n  parameter: slot_number\n  expected: an integer from 0 to 255\n  actual: \"300\""
	if err == nil || err.Error() != want {
		t.Fatalf("inventory error = %v, want %q", err, want)
	}
}
