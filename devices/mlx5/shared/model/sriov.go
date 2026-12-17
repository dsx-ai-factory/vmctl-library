// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/virtualfunction"
	"github.com/NVIDIA/vmctl/internal/diagnostic"
	"github.com/NVIDIA/vmctl/pkg/device"
)

// Capacity is independently bounded for this device; BF3 retains its 32 slots.
const MaxVFs = 63

func (m *Model) DeclareVFs(count uint16) error {
	if m.connectX9 || count == 0 || count > MaxVFs || m.parent != nil || m.embedded || m.enabled || m.vfCount != 0 {
		return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "BF4 host PF requires one declaration of 1 through 63 VFs before initialization"}
	}
	m.vfCount, m.vfLimit = count, count
	m.caps = m.maximumCaps()
	return nil
}
func (m *Model) NewVF(index uint16, memory device.Memory) (*Model, error) {
	if index >= m.vfLimit || !virtualfunction.CanOpen(index, m.vfLimit, m.vfEnabled[index], m.vfs[index] != nil) {
		return nil, &diagnostic.Error{Code: diagnostic.CodeUnavailable, Summary: "BF4 VF must be enabled by its PF and not already attached"}
	}
	vf, err := newModel(memory, m.connectX9)
	if err != nil {
		return nil, err
	}
	vf.parent, vf.function, vf.plane = m, index+1, m.plane
	vf.resourceLimits = m.resourceLimits
	vf.deviceGUID = m.deviceGUID
	vf.managedHost = true
	vf.hostAdmin = 2
	mac := m.port.mac
	mac[4] ^= 0x80
	mac[5] = byte(index+1) | (m.plane << 6)
	if configured := m.vfDefaultMAC[index]; configured != [6]byte{} {
		mac = configured
	}
	vf.SetMAC(mac)
	vf.SetStatistics(m.statistics)
	vf.resetResources()
	m.vfs[index] = vf
	m.publishVFInventory()
	return vf, nil
}
func (m *Model) SetVFInventoryPublisher(publish func(uint16)) {
	m.vfInventoryPublisher = publish
	m.publishVFInventory()
}
func (m *Model) publishVFInventory() {
	if m.vfInventoryPublisher == nil {
		return
	}
	attached := false
	for _, vf := range m.vfs {
		attached = attached || vf != nil
	}
	count := uint16(0)
	if attached {
		for index, on := range m.vfEnabled {
			if on {
				count = uint16(index + 1)
			}
		}
	}
	m.vfInventoryPublisher(count)
}
func (m *Model) setVFEnabled(function uint16, enabled bool, out []byte) {
	if m.parent != nil || m.embedded || function == 0 || function > m.vfLimit {
		m.resourceFailure(out, 3)
		return
	}
	index := function - 1
	if status := virtualfunction.ControlStatus(function, m.vfLimit, m.initialized, m.vfEnabled[index], enabled, m.vfs[index] != nil); status != 0 {
		m.resourceFailure(out, status)
		return
	}
	m.vfEnabled[index] = enabled
	m.publishVFInventory()
}
