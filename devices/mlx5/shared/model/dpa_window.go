// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
)

type dpaWindowResource struct {
	owner   uint16
	pd      uint32
	process dpa.Handle
}
type dpaHostWindow struct {
	model *Model
	owner uint16
	pd    uint32
}

// Runtime execution and these callbacks require the model resource lock.
func (w *dpaHostWindow) transfer(key uint32, a uint64, b []byte, write bool) error {
	ctx := w.model.mkeys[key>>8]
	if ctx == nil || get32(ctx, "mkc", "pd") != w.pd {
		return dpa.ErrPermission
	}
	return w.model.transferOwnedRegisteredMemory(w.owner, key, a, b, write)
}
func (w *dpaHostWindow) Read(key uint32, a uint64, b []byte) error {
	return w.transfer(key, a, b, false)
}
func (w *dpaHostWindow) Write(key uint32, a uint64, b []byte) error {
	return w.transfer(key, a, b, true)
}
func (m *Model) dpaWindowCommand(in, out []byte) error {
	fail := func(status byte) error { m.resourceFailure(out, status); return nil }
	r, status := dpa.DecodeRequest(in, len(out))
	if status != 0 {
		return fail(status)
	}
	if !m.initialized {
		return fail(4)
	}
	if r.UID == 0 || !m.userContexts[r.UID] {
		return fail(3)
	}
	if m.dpaProcesses == nil {
		return fail(5)
	}
	if r.Opcode != dpa.CreateObject {
		window, ok := m.dpaWindows[r.ID]
		if !ok || window.owner != r.UID {
			return fail(5)
		}
		if r.Opcode != dpa.DestroyObject {
			return fail(2)
		}
		_, exited, err := m.dpaProcesses.Status(r.UID, window.process)
		if err != nil {
			return fail(5)
		}
		if !exited {
			if err := m.dpaProcesses.UnbindWindow(r.UID, window.process, uint16(r.ID)); err != nil {
				return fail(5)
			}
		}
		delete(m.dpaWindows, r.ID)
		clear(out[:16])
		return nil
	}
	context := r.Context
	pd, processID := binary.BigEndian.Uint32(context[16:]), binary.BigEndian.Uint32(context[20:])
	clear(context[16:24])
	for _, v := range context {
		if v != 0 {
			return fail(3)
		}
	}
	handle, ok := m.dpaProcessIDs[processID]
	if !ok {
		return fail(5)
	}
	if _, exited, err := m.dpaProcesses.Status(r.UID, handle); err != nil || exited {
		return fail(5)
	}
	if !m.resources[resourceKey{0x800, pd}] || m.resourceOwners[resourceKey{0x800, pd}] != r.UID {
		return fail(3)
	}
	if m.nextDPAWindowID >= 0xffff {
		return fail(0xf)
	}
	id := m.nextDPAWindowID + 1
	if err := m.dpaProcesses.BindWindow(r.UID, handle, uint16(id), &dpaHostWindow{m, r.UID, pd}); err != nil {
		return fail(0xf)
	}
	if m.dpaWindows == nil {
		m.dpaWindows = make(map[uint32]dpaWindowResource)
	}
	m.dpaWindows[id] = dpaWindowResource{r.UID, pd, handle}
	m.nextDPAWindowID = id
	clear(out[:16])
	binary.BigEndian.PutUint32(out[8:], id)
	return nil
}
