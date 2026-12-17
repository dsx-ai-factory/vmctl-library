// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"fmt"
	sharedfirmware "github.com/NVIDIA/vmctl/devices/mlx5/shared/firmware"
	"github.com/NVIDIA/vmctl/internal/diagnostic"
	firmwarestate "github.com/NVIDIA/vmctl/pkg/device/firmware"
)

type firmwareIdentity struct {
	major, minor, sub uint16
	size              uint32
	psid              string
}

// SetFirmware loads metadata of the modeled active flash selection. Worker
// callers publish one immutable snapshot; register callbacks perform no I/O.
// BeginFirmwareReset marks HCA initialization busy without hiding PCI configuration.
func (m *Model) BeginFirmwareReset() {
	for {
		old := m.firmwareStatus.Load()
		if m.firmwareStatus.CompareAndSwap(old, (old&^1)+3) {
			return
		}
	}
}
func (m *Model) FirmwareToken() uint64 { return m.firmwareStatus.Load() }
func (m *Model) SetFirmware(version, psid string) error {
	return m.LoadFirmware(version, psid, m.FirmwareToken())
}
func (m *Model) LoadFirmware(version, psid string, token uint64) error {
	if len(psid) == 0 || len(psid) > 16 {
		return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: m.deviceName() + " modeled firmware PSID requires 1..16 bytes"}
	}
	parsed, err := firmwarestate.ParseVersion(version)
	if err != nil {
		return err
	}
	m.firmware.Store(&firmwareIdentity{major: parsed[0], minor: parsed[1], sub: parsed[2], psid: psid})
	m.firmwareStatus.CompareAndSwap(token, token&^1)
	return nil
}
func (m *Model) firmwareIdentity() *firmwareIdentity {
	if m.parent != nil {
		return m.parent.firmwareIdentity()
	}
	return m.firmware.Load()
}

// LoadBurnedFirmware publishes verified retained-selection metadata, separately
// from running metadata which is latched only at attach/reset.
func (m *Model) LoadBurnedFirmware(version, psid string, size uint32) error {
	if len(psid) == 0 || len(psid) > 16 {
		return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "invalid modeled firmware PSID"}
	}
	parsed, err := firmwarestate.ParseVersion(version)
	if err != nil {
		return err
	}
	m.burnedFirmware.Store(&firmwareIdentity{major: parsed[0], minor: parsed[1], sub: parsed[2], psid: psid, size: size})
	return nil
}
func (m *Model) burnedFirmwareIdentity() *firmwareIdentity {
	if m.parent != nil {
		return m.parent.burnedFirmwareIdentity()
	}
	if snapshot := m.burnedFirmware.Load(); snapshot != nil {
		return snapshot
	}
	return m.firmwareIdentity()
}
func (m *Model) CanManageFirmware() bool {
	if m.connectX9 {
		return m.plane == 0 && m.canManageBoard()
	}
	return m.sf == nil && m.plane == 0 && !m.managedHost
}
func (m *Model) ConfigureFirmwareControl(controller *sharedfirmware.Controller) error {
	if !m.CanManageFirmware() {
		return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "firmware updates require the primary management function"}
	}
	m.firmwareControl = controller
	return nil
}

// ConfigureFirmwareInventory supplies release metadata before the model starts.
// Unknown selections retain an absent date, including after a version change.
func (m *Model) ConfigureFirmwareInventory(value string) error {
	entries, err := sharedfirmware.ParseReleaseMetadata(value)
	if err != nil {
		return err
	}
	for _, e := range entries {
		v, err := firmwarestate.ParseVersion(e.Version)
		if err != nil {
			return err
		}
		if fmt.Sprintf("%d.%d.%d", v[0], v[1], v[2]) != e.Version {
			return fmt.Errorf("firmware inventory version must be canonical")
		}
	}
	m.firmwareReleaseMetadata = entries
	return nil
}
func (m *Model) firmwareBuildDate(fw *firmwareIdentity) uint32 {
	if m.parent != nil {
		return m.parent.firmwareBuildDate(fw)
	}
	return sharedfirmware.BuildDate(m.firmwareReleaseMetadata, fw.psid, fmt.Sprintf("%d.%d.%d", fw.major, fw.minor, fw.sub))
}
