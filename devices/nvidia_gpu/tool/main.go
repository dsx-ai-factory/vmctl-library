// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

// Command nvidia-gpu-tray connects a simulated GB200 tray's identity to the
// software that reports it.
//
//	nvidia-gpu-tray profile --base BASE --output OUTPUT [--sysfs ROOT]
//
// writes a mock NVML profile for the GPUs the stub driver bound, in a guest.
//
//	nvidia-gpu-tray inventory [--chassis-serial S] [--slot-number N]
//	    [--tray-index N] [--host-id N] [--link-mac MAC]
//
// prints the tray's compute node entry for the NVLink switch's inventory.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/nvidia-dev/vmctl/devices/nvidia_gpu/model"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		var usage usageError
		if errors.As(err, &usage) {
			os.Exit(2)
		}
		os.Exit(1)
	}
}

type usageError struct{ message string }

func (e usageError) Error() string { return e.message }

const usage = "usage: nvidia-gpu-tray profile --base BASE --output OUTPUT [--sysfs ROOT]\n" +
	"       nvidia-gpu-tray inventory [--chassis-serial S] [--slot-number N] [--tray-index N] [--host-id N] [--link-mac MAC]"

func run(args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return usageError{usage}
	}
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	switch args[0] {
	case "profile":
		base := flags.String("base", "", "mock NVML profile to start from")
		output := flags.String("output", "", "profile to write")
		sysfs := flags.String("sysfs", "/sys", "sysfs root")
		if err := flags.Parse(args[1:]); err != nil || *base == "" || *output == "" || flags.NArg() != 0 {
			return usageError{usage}
		}
		return writeProfile(*base, *output, *sysfs)
	case "inventory":
		values := map[string]*string{}
		for _, name := range []string{model.ParamChassisSerial, model.ParamSlotNumber, model.ParamTrayIndex, model.ParamHostID} {
			values[name] = flags.String(flagName(name), "", "")
		}
		linkMAC := flags.String("link-mac", "", "switch NIC cabled to the tray")
		if err := flags.Parse(args[1:]); err != nil || flags.NArg() != 0 {
			return usageError{usage}
		}
		set := map[string]bool{}
		flags.Visit(func(f *flag.Flag) { set[f.Name] = true })
		tray, err := model.ParseTray(func(name string) (string, bool) {
			return *values[name], set[flagName(name)]
		})
		if err != nil {
			return err
		}
		node, err := inventory(tray, *linkMAC)
		if err != nil {
			return err
		}
		encoder := json.NewEncoder(stdout)
		encoder.SetIndent("", "  ")
		return encoder.Encode(node)
	default:
		return usageError{usage}
	}
}

func flagName(parameter string) string {
	out := []byte(parameter)
	for i, c := range out {
		if c == '_' {
			out[i] = '-'
		}
	}
	return string(out)
}

// ComputeNode is one compute tray in the NVLink switch's inventory.
type ComputeNode struct {
	ChassisSerial string         `json:"chassis_serial"`
	SlotNumber    uint8          `json:"slot_number"`
	TrayIndex     uint8          `json:"tray_index"`
	HostID        uint8          `json:"host_id"`
	LinkMAC       string         `json:"link_mac,omitempty"`
	GPUs          []InventoryGPU `json:"gpus"`
}

// InventoryGPU is one GPU in the switch's inventory; uid is its fabric GUID.
type InventoryGPU struct {
	UID      string `json:"uid"`
	ModuleID uint8  `json:"module_id"`
}

func inventory(tray model.Tray, linkMAC string) (ComputeNode, error) {
	node := ComputeNode{
		ChassisSerial: tray.ChassisSerial,
		SlotNumber:    tray.SlotNumber,
		TrayIndex:     tray.TrayIndex,
		HostID:        tray.HostID,
		LinkMAC:       linkMAC,
	}
	for index := uint32(0); index < model.GPUs; index++ {
		gpu, err := tray.GPU(index)
		if err != nil {
			return ComputeNode{}, err
		}
		node.GPUs = append(node.GPUs, InventoryGPU{UID: fmt.Sprintf("0x%016x", gpu.FabricGUID), ModuleID: gpu.ModuleID})
	}
	return node, nil
}
