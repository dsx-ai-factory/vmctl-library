// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package main

import (
	"github.com/NVIDIA/vmctl/devices/bf4/model"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/checkpoint"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/functionpeer"
	"github.com/NVIDIA/vmctl/internal/diagnostic"
	"github.com/NVIDIA/vmctl/pkg/device"
	"github.com/NVIDIA/vmctl/pkg/device/native"
	"log"
	"strconv"
)

func vfCountParameter(s *native.Setup) (uint16, bool, error) {
	count := uint64(0)
	if value, ok := s.Parameter("num_vfs"); ok {
		var err error
		count, err = strconv.ParseUint(value, 10, 16)
		if err != nil {
			return 0, false, &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "invalid BF4 num_vfs", Cause: err}
		}
	}
	if count > model.MaxVFs {
		return 0, false, &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "BF4 num_vfs requires 0 through 63"}
	}
	enabled := count > 0
	if value, ok := s.Parameter("sriov_enabled"); ok {
		if value != "true" && value != "false" {
			return 0, false, &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "BF4 sriov_enabled requires true or false"}
		}
		enabled = value == "true"
	}
	if !enabled {
		count = 0
	}
	return uint16(count), enabled, nil
}
func configureSFParameters(s *native.Setup, m *model.Model) error {
	count, logSize := uint64(model.MaxSFs), uint64(10)
	for name, target := range map[string]*uint64{"num_sfs": &count, "sf_bar_size": &logSize} {
		if value, ok := s.Parameter(name); ok {
			parsed, err := strconv.ParseUint(value, 10, 16)
			if err != nil {
				return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "invalid BF4 SF geometry parameter", Cause: err}
			}
			*target = parsed
		}
	}
	if logSize > 255 {
		return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "BF4 SF size exponent exceeds supported range"}
	}
	return m.ConfigureSFGeometry(uint16(count), uint8(logSize))
}

// The host PF owns VF creation and DMA. Its authorized transport multiplexes
// each VF into an independent generation-bound channel to the paired manager.
func declareVFs(s *native.Setup, parent *model.Model, control *functionpeer.Endpoint, count uint16) error {
	if err := parent.DeclareVFs(model.MaxVFs); err != nil {
		return err
	}
	if err := parent.SetVFLimit(count); err != nil {
		return err
	}
	parent.SetVFInventoryPublisher(control.SetVFCount)
	if err := s.SRIOV(model.MaxVFs, 0x101e, func(vf *native.Setup, index uint16) error {
		if err := vf.EnableDMA(); err != nil {
			return err
		}
		if err := vf.UseNetwork(); err != nil {
			return err
		}
		memory, err := vf.Host().Memory()
		if err != nil {
			return err
		}
		if err := parent.SetVFDefaultGUID(index+1, control.Function(index+1).DesiredGUID()); err != nil {
			return err
		}
		if err := parent.SetVFDefaultMAC(index+1, control.Function(index+1).DesiredMAC()); err != nil {
			return err
		}
		child, err := parent.NewVF(index, memory)
		if err != nil {
			return err
		}
		link, err := control.OpenFunction(index + 1)
		if err != nil {
			child.Close()
			return err
		}
		child.SetPacketLink(link)
		if err := vf.OnClose(func() error { child.Close(); link.Close(); return nil }); err != nil {
			return err
		}
		if err := vf.PCI(device.PCIIdentity{VendorID: 0x15b3, DeviceID: 0x101e, ClassID: 0x0200}); err != nil {
			return err
		}
		if err := vf.BAR(model.BARSize, child.Read, func(o, v uint64, n uint32) {
			if err := child.Write(o, v, n); err != nil {
				log.Printf("warning: BF4 VF register write: %v", err)
			}
		}); err != nil {
			return err
		}
		notifier, err := vf.OnEvent(func() error {
			if err := child.SetHostControl(control.Enabled(), link.Admin()); err != nil {
				return err
			}
			if err := child.HandleEvents(); err != nil {
				return err
			}
			link.SetLocalVport(child.LocalVport())
			return nil
		})
		if err != nil {
			return err
		}
		child.SetNotifier(notifier)
		link.SetNotifier(notifier)
		if err := vf.MSIXWords(model.MSIXVectors, child.MSIXPendingWord); err != nil {
			return err
		}
		if err := vf.OnReset(func() { child.Reset(); link.Discard(); link.SetLocalVport(child.LocalVport()) }); err != nil {
			return err
		}
		if err := vf.Checkpoint(&checkpoint.NIC{Model: child}); err != nil {
			return err
		}
		return vf.Attach()
	}); err != nil {
		return err
	}
	return s.VFCapacity(func() uint16 { return count })
}
