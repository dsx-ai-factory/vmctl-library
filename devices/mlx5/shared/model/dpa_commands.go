// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"errors"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"time"
)

func (m *Model) dpaMemoryCommand(in, out []byte) error {
	if len(out) < 16 {
		m.resourceFailure(out, 0x51)
		return nil
	}
	if !m.initialized {
		m.resourceFailure(out, 4)
		return nil
	}
	owner := binary.BigEndian.Uint16(in[2:4])
	if owner == 0 || !m.userContexts[owner] {
		m.resourceFailure(out, 3)
		return nil
	}
	if m.dpaProcesses == nil {
		m.resourceFailure(out, 5)
		return nil
	}
	if status := m.dpaProcesses.MemoryCommand(owner, in, out); status != 0 {
		m.resourceFailure(out, status)
	}
	return nil
}

// dpaProcessCommand admits only the baseline static executable form. Device
// resource serialization protects wire IDs and registered-image snapshots.
// Query reports the loaded code segment, real DUMEM heap and process status.
func (m *Model) dpaProcessCommand(in, out []byte) error {
	fail := func(status byte) error { m.resourceFailure(out, status); return nil }
	if len(in) >= 2 && binary.BigEndian.Uint16(in) == 0xa01 {
		outbox := len(in) >= 24 && binary.BigEndian.Uint64(in[16:]) == 8
		owner, process, window, status := dpa.DecodeDefaultWindowModify(in, len(out))
		if outbox {
			owner, process, window, status = dpa.DecodeDefaultOutboxModify(in, len(out))
		}
		if status != 0 {
			return fail(status)
		}
		if !m.initialized {
			return fail(4)
		}
		if owner == 0 || !m.userContexts[owner] {
			return fail(3)
		}
		handle, ok := m.dpaProcessIDs[process]
		if !ok || m.dpaProcesses == nil {
			return fail(5)
		}
		if outbox {
			resource, ok := m.dpaOutboxes[window]
			if !ok || resource.owner != owner || resource.process != handle {
				return fail(5)
			}
			if err := m.dpaProcesses.SetDefaultOutbox(owner, handle, uint16(window)); err != nil {
				return fail(5)
			}
			clear(out[:16])
			return nil
		}
		resource, ok := m.dpaWindows[window]
		if !ok || resource.owner != owner || resource.process != handle {
			return fail(5)
		}
		if err := m.dpaProcesses.SetDefaultWindow(owner, handle, uint16(window)); err != nil {
			return fail(5)
		}
		clear(out[:16])
		return nil
	}
	request, status := dpa.DecodeRequest(in, len(out))
	if status != 0 {
		return fail(status)
	}
	if !m.initialized {
		return fail(4)
	}
	owner := request.UID
	if owner == 0 || !m.userContexts[owner] {
		return fail(3)
	}
	if request.Opcode != dpa.CreateObject {
		handle, ok := m.dpaProcessIDs[request.ID]
		if !ok || m.dpaProcesses == nil {
			return fail(5)
		}
		if _, _, err := m.dpaProcesses.Status(owner, handle); err != nil {
			return fail(5)
		}
		if request.Opcode == dpa.QueryObject {
			if err := m.dpaProcesses.QueryProcess(owner, handle, out); err != nil {
				return fail(5)
			}
			return nil
		}
		for _, uar := range m.dpaUARs {
			if uar.process == handle {
				return fail(6)
			}
		}
		for _, thread := range m.dpaThreads {
			if thread.process == handle {
				return fail(6)
			}
		}
		for _, window := range m.dpaWindows {
			if window.process == handle {
				return fail(6)
			}
		}
		if err := m.dpaProcesses.Destroy(owner, handle); err != nil {
			return fail(5)
		}
		delete(m.dpaProcessIDs, request.ID)
		delete(m.dpaProcessEvents, request.ID)
		clear(out[:16])
		return nil
	}
	if !dpa.BaselineProcessContext(request) {
		return fail(3)
	}
	if m.nextDPAProcessID == ^uint32(0) {
		return fail(0xf)
	}
	if err := dpa.ValidateProcessSignatureReference(owner, request, m.readOwnedRegisteredMemory); err != nil {
		return fail(3)
	}
	raw, err := m.readDPAImage(owner, request)
	if err != nil {
		return fail(3)
	}
	defer clear(raw)
	if m.dpaProcesses == nil {
		// Bounded software execution profile. Optional PCC discovery exposes
		// its implemented user-code target and objects, not firmware execution.
		m.dpaProcesses, err = dpa.NewProcesses(8, 256, 64<<20, 512<<20)
		if err != nil {
			return fail(0xf)
		}
	}
	handle, _, err := m.dpaProcesses.CreateImage(owner, raw, m.dpaLibraries)
	if errors.Is(err, dpa.ErrLimit) {
		return fail(0xf)
	}
	if err != nil {
		return fail(3)
	}
	wireID := m.nextDPAProcessID + 1
	if err := m.dpaProcesses.BindHeap(owner, handle, wireID, 0x100000000, 32<<20, 12); err != nil {
		_ = m.dpaProcesses.Destroy(owner, handle)
		return fail(3)
	}
	if err := m.dpaProcesses.BindTimeSource(owner, handle, func() uint64 { return uint64(time.Since(m.started).Microseconds()) }); err != nil {
		_ = m.dpaProcesses.Destroy(owner, handle)
		return fail(3)
	}
	// Device extension zero is the process's local emulated device. Its
	// runtime-issued token matches the local thread header; cross-device
	// extensions are not implicitly authorized.
	if err := m.dpaProcesses.BindUARExtension(owner, handle, 0, 0); err != nil {
		_ = m.dpaProcesses.Destroy(owner, handle)
		return fail(3)
	}
	if m.dpaProcessIDs == nil {
		m.dpaProcessIDs = make(map[uint32]dpa.Handle)
	}
	m.dpaProcessIDs[wireID] = handle
	m.nextDPAProcessID = wireID
	clear(out[:16])
	binary.BigEndian.PutUint32(out[8:], wireID)
	return nil
}

// ConfigureDPALibraries snapshots explicitly provisioned user libraries before
// guest execution. Reset retains this attachment configuration. Live processes
// cannot have their loader dependencies changed beneath them.
func (m *Model) ConfigureDPALibraries(libraries map[string][]byte) error {
	if len(m.dpaProcessIDs) != 0 {
		return dpa.ErrBusy
	}
	snapshot, err := dpa.SnapshotLibraries(libraries)
	if err != nil {
		return err
	}
	if m.pccReactionPoint && len(snapshot["libflexio-al-cp.so"]) == 0 {
		return dpa.ErrPermission
	}
	m.dpaLibraries = snapshot
	return nil
}
