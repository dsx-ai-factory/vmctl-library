// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NVIDIA/vmctl/devices/nvidia_gpu/model"
	"gopkg.in/yaml.v3"
)

// Differs from the base profile's platform values, so a test passes only if
// the tool rewrote them.
var testTray = model.Tray{ChassisSerial: "1822725100777", SlotNumber: 22, TrayIndex: 12, HostID: 2}

// fakeSysfs lays out what the stub driver exposes for the tray's GPUs at the
// given PCI addresses, gpu i at addresses[i].
func fakeSysfs(t *testing.T, tray model.Tray, addresses ...string) string {
	t.Helper()
	root := t.TempDir()
	driver := filepath.Join(root, "bus/pci/drivers/nvidia")
	for _, control := range []string{"bind", "unbind", "new_id"} {
		write(t, filepath.Join(driver, control), "")
	}
	for i, address := range addresses {
		gpu, err := tray.GPU(uint32(i))
		if err != nil {
			t.Fatal(err)
		}
		dir := filepath.Join(driver, address)
		for name, text := range map[string]string{
			"gpu_index":      fmt.Sprint(gpu.Index),
			"module_id":      fmt.Sprint(gpu.ModuleID),
			"uuid":           gpu.UUID,
			"chassis_serial": tray.ChassisSerial,
			"slot_number":    fmt.Sprint(tray.SlotNumber),
			"tray_index":     fmt.Sprint(tray.TrayIndex),
			"host_id":        fmt.Sprint(tray.HostID),
			// Not yet told anything by the switch.
			"fabric_state":        "1",
			"fabric_clique_id":    "0",
			"fabric_cluster_uuid": "00000000-0000-0000-0000-000000000000",
		} {
			write(t, filepath.Join(dir, name), text+"\n")
		}
	}
	return root
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// profileView is the part of a mock NVML profile the tool writes.
type profileView struct {
	DeviceDefaults struct {
		Name     string `yaml:"name"`
		Platform struct {
			ChassisSerialNumber string `yaml:"chassis_serial_number"`
			SlotNumber          int    `yaml:"slot_number"`
			TrayIndex           int    `yaml:"tray_index"`
			HostID              int    `yaml:"host_id"`
			PeerType            string `yaml:"peer_type"`
		} `yaml:"platform"`
	} `yaml:"device_defaults"`
	Devices []struct {
		Index       int    `yaml:"index"`
		UUID        string `yaml:"uuid"`
		Serial      string `yaml:"serial"`
		MinorNumber int    `yaml:"minor_number"`
		PCI         struct {
			BusID string `yaml:"bus_id"`
		} `yaml:"pci"`
		Platform struct {
			ModuleID int `yaml:"module_id"`
		} `yaml:"platform"`
	} `yaml:"devices"`
}

func generate(t *testing.T, sysfs string) profileView {
	t.Helper()
	output := filepath.Join(t.TempDir(), "etc/nvml-mock/config.yaml")
	if err := run([]string{"profile", "--base", "testdata/profile.yaml", "--output", output, "--sysfs", sysfs}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	var view profileView
	if err := yaml.Unmarshal(data, &view); err != nil {
		t.Fatal(err)
	}
	return view
}

func TestProfileDescribesBoundGPUs(t *testing.T) {
	// Listed out of PCI order: NVML enumerates by address.
	sysfs := fakeSysfs(t, testTray, "0000:03:00.0", "0000:01:00.0", "0000:0a:00.0", "0000:02:00.0")
	view := generate(t, sysfs)

	p := view.DeviceDefaults.Platform
	if p.ChassisSerialNumber != "1822725100777" || p.SlotNumber != 22 || p.TrayIndex != 12 || p.HostID != 2 {
		t.Fatalf("platform = %+v", p)
	}
	if view.DeviceDefaults.Name != "Synthetic test GPU" || p.PeerType != "switch_connected" {
		t.Fatalf("base profile values were not kept: name %q, peer type %q", view.DeviceDefaults.Name, p.PeerType)
	}
	wantOrder := []struct {
		busID string
		gpu   uint32
	}{{"00000000:01:00.0", 1}, {"00000000:02:00.0", 3}, {"00000000:03:00.0", 0}, {"00000000:0A:00.0", 2}}
	if len(view.Devices) != len(wantOrder) {
		t.Fatalf("devices = %d, want %d", len(view.Devices), len(wantOrder))
	}
	for position, want := range wantOrder {
		gpu, err := testTray.GPU(want.gpu)
		if err != nil {
			t.Fatal(err)
		}
		got := view.Devices[position]
		if got.Index != position || got.MinorNumber != position || got.PCI.BusID != want.busID ||
			got.UUID != gpu.UUID || got.Platform.ModuleID != int(gpu.ModuleID) {
			t.Fatalf("device %d = %+v, want bus %s, %+v", position, got, want.busID, gpu)
		}
		wantSerial := fmt.Sprintf("TEST-BOARD-%c", 'A'+want.gpu)
		if got.Serial != wantSerial {
			t.Fatalf("device %d serial = %q, want %q", position, got.Serial, wantSerial)
		}
	}
}

func TestProfileKeepsOnlyBoundGPUs(t *testing.T) {
	view := generate(t, fakeSysfs(t, testTray, "0000:01:00.0", "0000:02:00.0"))
	if len(view.Devices) != 2 {
		t.Fatalf("devices = %d, want 2", len(view.Devices))
	}
}

// The switch's inventory and the guest's nvidia-smi must name the same GPUs:
// the uid of each inventory GPU is the fabric GUID the mock NVML derives from
// the UUID in the generated profile.
func TestInventoryMatchesProfile(t *testing.T) {
	view := generate(t, fakeSysfs(t, testTray, "0000:01:00.0", "0000:02:00.0", "0000:03:00.0", "0000:04:00.0"))
	var out bytes.Buffer
	if err := run([]string{"inventory", "--chassis-serial", "1822725100777", "--slot-number", "22",
		"--tray-index", "12", "--host-id", "2",
		"--link-macs", "02:72:01:00:01:01,02:72:01:00:02:01,02:72:01:00:03:01,02:72:01:00:04:01"}, &out); err != nil {
		t.Fatal(err)
	}
	var node ComputeNode
	if err := json.Unmarshal(out.Bytes(), &node); err != nil {
		t.Fatal(err)
	}
	if node.ChassisSerial != "1822725100777" || node.SlotNumber != 22 || node.TrayIndex != 12 ||
		node.HostID != 2 || len(node.GPUs) != 4 {
		t.Fatalf("inventory = %+v", node)
	}
	byModule := map[int]string{}
	for _, gpu := range node.GPUs {
		byModule[int(gpu.ModuleID)] = gpu.UID
		// Each GPU has its own NVLink, in module order.
		if want := fmt.Sprintf("02:72:01:00:%02d:01", gpu.ModuleID); gpu.LinkMAC != want {
			t.Fatalf("module %d link MAC = %q, want %q", gpu.ModuleID, gpu.LinkMAC, want)
		}
	}
	for _, device := range view.Devices {
		want := fmt.Sprintf("0x%016x", model.FabricGUID(device.UUID))
		if byModule[device.Platform.ModuleID] != want {
			t.Fatalf("module %d: inventory uid %s, profile fabric GUID %s", device.Platform.ModuleID, byModule[device.Platform.ModuleID], want)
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

func TestProfileErrors(t *testing.T) {
	mismatched := fakeSysfs(t, testTray, "0000:01:00.0")
	other := testTray
	other.TrayIndex = 13
	otherRoot := fakeSysfs(t, other, "0000:02:00.0")
	if err := os.Rename(filepath.Join(otherRoot, "bus/pci/drivers/nvidia/0000:02:00.0"),
		filepath.Join(mismatched, "bus/pci/drivers/nvidia/0000:02:00.0")); err != nil {
		t.Fatal(err)
	}
	badNumber := fakeSysfs(t, testTray, "0000:01:00.0")
	write(t, filepath.Join(badNumber, "bus/pci/drivers/nvidia/0000:01:00.0/module_id"), "x\n")
	missing := t.TempDir()

	for _, tt := range []struct {
		name  string
		sysfs string
		want  []string
	}{
		{"no driver", missing, []string{"cannot list GPUs bound to the nvidia driver",
			"expected directory: " + filepath.Join(missing, "bus/pci/drivers/nvidia"),
			"hint: load the simulated GPU's stub driver first", "system error:"}},
		{"no GPUs", fakeSysfs(t, testTray), []string{"no GPUs are bound to the nvidia driver",
			"hint: attach the simulated GPU device to this VM and load its stub driver"}},
		{"different trays", mismatched, []string{"GPUs report different trays", "TrayIndex:12", "TrayIndex:13"}},
		{"bad attribute", badNumber, []string{"invalid simulated GPU attribute",
			"expected: an unsigned 8-bit integer", `actual: "x"`}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			output := filepath.Join(t.TempDir(), "config.yaml")
			err := run([]string{"profile", "--base", "testdata/profile.yaml", "--output", output, "--sysfs", tt.sysfs}, &bytes.Buffer{})
			if err == nil {
				t.Fatal("profile succeeded")
			}
			for _, want := range tt.want {
				if !strings.Contains(err.Error(), want) {
					t.Fatalf("error %q does not contain %q", err, want)
				}
			}
			if _, statErr := os.Stat(output); !os.IsNotExist(statErr) {
				t.Fatalf("profile written despite the error: %v", statErr)
			}
		})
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

// setFabric records what the switch told the GPU at address, as the stub
// driver exposes it.
func setFabric(t *testing.T, sysfs, address, state, clique, cluster string) {
	t.Helper()
	dir := filepath.Join(sysfs, "bus/pci/drivers/nvidia", address)
	write(t, filepath.Join(dir, "fabric_state"), state+"\n")
	write(t, filepath.Join(dir, "fabric_clique_id"), clique+"\n")
	write(t, filepath.Join(dir, "fabric_cluster_uuid"), cluster+"\n")
}

func TestOverridesCarryEachGPUsFabricInNVMLOrder(t *testing.T) {
	sysfs := fakeSysfs(t, testTray, "0000:02:00.0", "0000:01:00.0")
	domain := "11111111-2222-3333-4444-555555555555"
	setFabric(t, sysfs, "0000:01:00.0", "3", "32766", domain)
	setFabric(t, sysfs, "0000:02:00.0", "1", "0", "00000000-0000-0000-0000-000000000000")
	output := filepath.Join(t.TempDir(), "run/nvml-mock/overrides.yaml")
	if err := run([]string{"overrides", "--output", output, "--sysfs", sysfs}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	want := `# Generated by nvidia-gpu-tray from the simulated GPUs' fabric state.
devices:
    "0":
        fabric:
            state: completed
            clique_id: 32766
            cluster_uuid: 11111111-2222-3333-4444-555555555555
    "1":
        fabric:
            state: not_started
            clique_id: 0
            cluster_uuid: 00000000-0000-0000-0000-000000000000
`
	if string(data) != want {
		t.Fatalf("overrides:\n%s\nwant:\n%s", data, want)
	}
}

func TestOverridesRejectAnUnknownFabricState(t *testing.T) {
	sysfs := fakeSysfs(t, testTray, "0000:01:00.0")
	setFabric(t, sysfs, "0000:01:00.0", "9", "0", "00000000-0000-0000-0000-000000000000")
	err := run([]string{"overrides", "--output", filepath.Join(t.TempDir(), "o.yaml"), "--sysfs", sysfs}, &bytes.Buffer{})
	want := "simulated GPU reports an unknown fabric state\n  GPU: 0000:01:00.0\n  expected: 1, 2 or 3\n  actual: 9"
	if err == nil || err.Error() != want {
		t.Fatalf("overrides error = %v, want %q", err, want)
	}
}
