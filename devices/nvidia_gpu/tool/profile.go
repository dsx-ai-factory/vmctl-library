// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/nvidia-dev/vmctl/devices/nvidia_gpu/model"
	"gopkg.in/yaml.v3"
)

// boundGPU is one GPU function the stub driver bound, as sysfs shows it.
type boundGPU struct {
	address  string // PCI address, as sysfs names the device
	index    uint32
	moduleID uint8
	uuid     string
	tray     model.Tray
	// fabric is what the NVLink switch last told the GPU.
	fabric gpuFabric
}

// gpuFabric is a GPU's fabric state as the stub driver exposes it.
type gpuFabric struct {
	state       uint8
	cliqueID    uint32
	clusterUUID string
}

// readBoundGPUs lists the GPUs bound to the stub driver under root, in PCI
// address order, which is the order NVML enumerates them.
func readBoundGPUs(root string) ([]boundGPU, error) {
	driver := filepath.Join(root, "bus/pci/drivers/nvidia")
	entries, err := os.ReadDir(driver)
	if err != nil {
		return nil, fmt.Errorf("cannot list GPUs bound to the nvidia driver\n  expected directory: %s\n  hint: load the simulated GPU's stub driver first\n  system error: %w", driver, err)
	}
	var gpus []boundGPU
	for _, entry := range entries {
		if strings.Count(entry.Name(), ":") != 2 {
			continue // driver controls such as bind and new_id
		}
		gpu, err := readBoundGPU(filepath.Join(driver, entry.Name()), entry.Name())
		if err != nil {
			return nil, err
		}
		gpus = append(gpus, gpu)
	}
	if len(gpus) == 0 {
		return nil, fmt.Errorf("no GPUs are bound to the nvidia driver\n  driver: %s\n  hint: attach the simulated GPU device to this VM and load its stub driver", driver)
	}
	sort.Slice(gpus, func(i, j int) bool { return gpus[i].address < gpus[j].address })
	for _, gpu := range gpus[1:] {
		if gpu.tray != gpus[0].tray {
			return nil, fmt.Errorf("GPUs report different trays\n  %s: %+v\n  %s: %+v", gpus[0].address, gpus[0].tray, gpu.address, gpu.tray)
		}
	}
	return gpus, nil
}

func readBoundGPU(dir, address string) (boundGPU, error) {
	read := func(name string) (string, error) {
		data, err := os.ReadFile(filepath.Join(dir, name)) // #nosec G304 G703 -- Read fixed attribute names beneath the operator-selected sysfs driver entry; kernel PCI entries intentionally use symlinks.
		if err != nil {
			return "", fmt.Errorf("cannot read simulated GPU attribute\n  attribute: %s\n  system error: %w", filepath.Join(dir, name), err)
		}
		return strings.TrimSpace(string(data)), nil
	}
	number := func(name string, bits int) (uint64, error) {
		text, err := read(name)
		if err != nil {
			return 0, err
		}
		value, err := strconv.ParseUint(text, 10, bits)
		if err != nil {
			return 0, fmt.Errorf("invalid simulated GPU attribute\n  attribute: %s\n  expected: an unsigned %d-bit integer\n  actual: %q", filepath.Join(dir, name), bits, text)
		}
		return value, nil
	}
	gpu := boundGPU{address: address}
	var err error
	if gpu.uuid, err = read("uuid"); err != nil {
		return boundGPU{}, err
	}
	if gpu.tray.ChassisSerial, err = read("chassis_serial"); err != nil {
		return boundGPU{}, err
	}
	if gpu.fabric.clusterUUID, err = read("fabric_cluster_uuid"); err != nil {
		return boundGPU{}, err
	}
	fields := []struct {
		name string
		bits int
		set  func(uint64)
	}{
		{"gpu_index", 32, func(v uint64) { gpu.index = uint32(v) }},                  // #nosec G115 -- The loop calls this setter only after ParseUint succeeds with this field's matching destination bit width.
		{"module_id", 8, func(v uint64) { gpu.moduleID = uint8(v) }},                 // #nosec G115 -- The loop calls this setter only after ParseUint succeeds with this field's matching destination bit width.
		{"slot_number", 8, func(v uint64) { gpu.tray.SlotNumber = uint8(v) }},        // #nosec G115 -- The loop calls this setter only after ParseUint succeeds with this field's matching destination bit width.
		{"tray_index", 8, func(v uint64) { gpu.tray.TrayIndex = uint8(v) }},          // #nosec G115 -- The loop calls this setter only after ParseUint succeeds with this field's matching destination bit width.
		{"host_id", 8, func(v uint64) { gpu.tray.HostID = uint8(v) }},                // #nosec G115 -- The loop calls this setter only after ParseUint succeeds with this field's matching destination bit width.
		{"fabric_state", 8, func(v uint64) { gpu.fabric.state = uint8(v) }},          // #nosec G115 -- The loop calls this setter only after ParseUint succeeds with this field's matching destination bit width.
		{"fabric_clique_id", 32, func(v uint64) { gpu.fabric.cliqueID = uint32(v) }}, // #nosec G115 -- The loop calls this setter only after ParseUint succeeds with this field's matching destination bit width.
	}
	for _, field := range fields {
		value, err := number(field.name, field.bits)
		if err != nil {
			return boundGPU{}, err
		}
		field.set(value)
	}
	return gpu, nil
}

// nvmlBusID renders a sysfs PCI address the way NVML reports it: an
// eight-digit domain and upper-case hex.
func nvmlBusID(address string) string {
	return strings.ToUpper("0000" + address)
}

func writeProfile(basePath, outputPath, sysfs string) error {
	gpus, err := readBoundGPUs(sysfs)
	if err != nil {
		return err
	}
	base, err := os.ReadFile(basePath) // #nosec G304 G703 -- The local CLI operator explicitly selects the base profile with --base.
	if err != nil {
		return fmt.Errorf("cannot read the base mock NVML profile\n  expected file: %s\n  system error: %w", basePath, err)
	}
	profile, err := buildProfile(base, gpus)
	if err != nil {
		return fmt.Errorf("%w\n  base profile: %s", err, basePath)
	}
	return writeAtomically(outputPath, profile, "mock NVML profile")
}

// buildProfile rewrites a mock NVML profile for the bound GPUs. The tray's
// place goes into device_defaults.platform; each device entry gets its GPU's
// UUID, PCI address, minor number and module ID. Everything else in the base
// profile, including per-device board serials, is kept.
func buildProfile(base []byte, gpus []boundGPU) ([]byte, error) {
	var document yaml.Node
	if err := yaml.Unmarshal(base, &document); err != nil {
		return nil, fmt.Errorf("cannot parse the base mock NVML profile\n  system error: %w", err)
	}
	if document.Kind != yaml.DocumentNode || len(document.Content) != 1 || document.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("the base mock NVML profile is not a YAML mapping")
	}
	root := document.Content[0]
	defaults := mapping(root, "device_defaults")
	platform := mapping(defaults, "platform")
	tray := gpus[0].tray
	setScalar(platform, "chassis_serial_number", "!!str", tray.ChassisSerial)
	setScalar(platform, "slot_number", "!!int", strconv.Itoa(int(tray.SlotNumber)))
	setScalar(platform, "tray_index", "!!int", strconv.Itoa(int(tray.TrayIndex)))
	setScalar(platform, "host_id", "!!int", strconv.Itoa(int(tray.HostID)))

	devices := value(root, "devices")
	if devices == nil || devices.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("the base mock NVML profile has no devices list")
	}
	entries := make([]*yaml.Node, 0, len(gpus))
	for position, gpu := range gpus {
		if int(gpu.index) >= len(devices.Content) {
			return nil, fmt.Errorf("the base mock NVML profile has no device entry for a GPU\n  GPU index: %d\n  device entries: %d", gpu.index, len(devices.Content))
		}
		entry := devices.Content[gpu.index]
		if entry.Kind != yaml.MappingNode {
			return nil, fmt.Errorf("the base mock NVML profile's device entry %d is not a mapping", gpu.index)
		}
		setScalar(entry, "index", "!!int", strconv.Itoa(position))
		setScalar(entry, "uuid", "!!str", gpu.uuid)
		setScalar(entry, "minor_number", "!!int", strconv.Itoa(position))
		setScalar(mapping(entry, "pci"), "bus_id", "!!str", nvmlBusID(gpu.address))
		setScalar(mapping(entry, "platform"), "module_id", "!!int", strconv.Itoa(int(gpu.moduleID)))
		entries = append(entries, entry)
	}
	devices.Content = entries

	out, err := yaml.Marshal(&document)
	if err != nil {
		return nil, fmt.Errorf("cannot render the mock NVML profile\n  system error: %w", err)
	}
	return append([]byte("# Generated by nvidia-gpu-tray from the simulated GPUs in sysfs.\n"), out...), nil
}

// value returns the value node of key in a mapping, or nil.
func value(node *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			return node.Content[i+1]
		}
	}
	return nil
}

// mapping returns the mapping under key, creating it when absent.
func mapping(node *yaml.Node, key string) *yaml.Node {
	if child := value(node, key); child != nil && child.Kind == yaml.MappingNode {
		return child
	}
	child := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	setNode(node, key, child)
	return child
}

func setScalar(node *yaml.Node, key, tag, text string) {
	setNode(node, key, &yaml.Node{Kind: yaml.ScalarNode, Tag: tag, Value: text})
}

func setNode(node *yaml.Node, key string, child *yaml.Node) {
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			child.LineComment = node.Content[i+1].LineComment
			node.Content[i+1] = child
			return
		}
	}
	node.Content = append(node.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, child)
}
