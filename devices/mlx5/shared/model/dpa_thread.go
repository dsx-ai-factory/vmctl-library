// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"context"
	"encoding/binary"
	"errors"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
)

type dpaThreadResource struct {
	owner   uint16
	process dpa.Handle
	state   *dpa.Thread
}

func (m *Model) dpaThreadCommand(in, out []byte) error {
	fail := func(status byte) error { m.resourceFailure(out, status); return nil }
	if len(in) >= 2 && binary.BigEndian.Uint16(in) == 0xa01 {
		start, status := dpa.DecodeThreadStart(in, len(out))
		if status != 0 {
			return fail(status)
		}
		if !m.initialized {
			return fail(4)
		}
		if start.Owner == 0 || !m.userContexts[start.Owner] {
			return fail(3)
		}
		resource, ok := m.dpaThreads[start.ID]
		if !ok || resource.owner != start.Owner || m.dpaProcesses == nil {
			return fail(5)
		}
		var argument *uint64
		if start.ReplaceArgument {
			argument = &start.Argument
		}
		schedule, err := m.dpaProcesses.EnableThread(start.Owner, resource.process, resource.state, argument)
		if err != nil {
			return fail(6)
		}
		if schedule {
			m.schedule(packetWork{model: m, id: start.ID, kind: workDPA})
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
	if request.UID == 0 || !m.userContexts[request.UID] {
		return fail(3)
	}
	if m.dpaProcesses == nil {
		return fail(5)
	}
	if request.Opcode != dpa.CreateObject {
		resource, ok := m.dpaThreads[request.ID]
		if !ok || resource.owner != request.UID {
			return fail(5)
		}
		if request.Opcode == dpa.QueryObject {
			if err := m.dpaProcesses.QueryThread(request.UID, resource.process, resource.state, uint16(request.ID), out); err != nil {
				return fail(5)
			}
			return nil
		}
		if request.Opcode != dpa.DestroyObject {
			return fail(2)
		}
		for _, cq := range m.cqs {
			if cq.dumem != 0 && cq.dpaThread == request.ID {
				return fail(6)
			}
		}
		if err := m.dpaProcesses.DestroyThread(request.UID, resource.process, resource.state); err != nil {
			return fail(5)
		}
		delete(m.dpaThreads, request.ID)
		clear(out[:16])
		return nil
	}
	decoded, status := dpa.DecodeThreadCreate(in, len(out))
	if status != 0 {
		return fail(status)
	}
	handle, ok := m.dpaProcessIDs[decoded.Process]
	if !ok {
		return fail(5)
	}
	if _, exited, err := m.dpaProcesses.Status(decoded.Owner, handle); err != nil || exited {
		return fail(5)
	}
	// This profile reserves one 16-bit interrupt identity per thread. IDs
	// remain monotonic across reset so a stale identity cannot target a reuse.
	if m.nextDPAThreadID >= 0xffff {
		return fail(0xf)
	}
	// Separate process-private runtime placement; no UAR is bound by creation.
	state, err := m.dpaProcesses.CreateThread(decoded.Owner, handle, decoded, 0x180000000, 32<<20, 65536, 0)
	if errors.Is(err, dpa.ErrLimit) {
		return fail(0xf)
	}
	if err != nil {
		return fail(3)
	}
	id := m.nextDPAThreadID + 1
	if m.dpaThreads == nil {
		m.dpaThreads = make(map[uint32]dpaThreadResource)
	}
	m.dpaThreads[id] = dpaThreadResource{decoded.Owner, handle, state}
	m.nextDPAThreadID = id
	clear(out[:16])
	binary.BigEndian.PutUint32(out[8:], id)
	return nil
}

// runDPAThread executes on the existing serialized frontend event dispatcher.
// Each invocation has a finite budget; runnable/retriggered work rejoins FIFO.
func (m *Model) runDPAThread(id uint32) (bool, error) {
	resource, ok := m.dpaThreads[id]
	if !ok || m.dpaProcesses == nil {
		return false, nil
	}
	err := m.dpaProcesses.Run(context.Background(), resource.owner, resource.process, resource.state, 1000)
	if err == nil {
		return true, nil
	}
	var stop *dpa.ThreadStop
	if errors.As(err, &stop) {
		if stop.Reason == dpa.ThreadRetrigger {
			if err := m.dpaProcesses.TriggerThread(resource.owner, resource.process, resource.state); err != nil {
				return false, err
			}
			return true, nil
		}
		return false, nil
	}
	var exit *dpa.ProcessExit
	if errors.As(err, &exit) {
		m.queueDPAProcessEvent(resource.process)
		return false, nil
	}
	m.queueDPAProcessEvent(resource.process)
	return false, err
}

// notifyDPAThread routes an owned CQ notification to its reserved thread identity.
// Runtime state coalesces interrupts arriving while an execution slice is queued.
func (m *Model) notifyDPAThread(owner uint16, id uint32) error {
	resource, ok := m.dpaThreads[id]
	if !ok || resource.owner != owner || m.dpaProcesses == nil {
		return dpa.ErrPermission
	}
	schedule, err := m.dpaProcesses.NotifyThread(owner, resource.process, resource.state)
	if err != nil {
		return err
	}
	if schedule {
		m.schedule(packetWork{model: m, id: id, kind: workDPA})
	}
	return nil
}
