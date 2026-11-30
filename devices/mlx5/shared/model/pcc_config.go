// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"errors"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
)

// A staged object retains the public host's multi-slot batch and pins its
// command channel and worker queues. Only a committed binding has runtime state.
type pccConfigResource struct {
	binding   *pccRateBinding
	outbox    uint32
	owner     uint16
	request   dpa.PCCCreate
	resources pccResources
	slots     dpa.PCCSlots
}

func (m *Model) pccConfigCommand(in, out []byte) error {
	fail := func(status byte) error { m.resourceFailure(out, status); return nil }
	if len(in) < 16 {
		return fail(0x50)
	}
	if len(out) < 16 {
		return fail(0x51)
	}
	if !m.initialized {
		return fail(4)
	}
	owner := binary.BigEndian.Uint16(in[2:])
	if owner == 0 || !m.userContexts[owner] {
		return fail(3)
	}
	op := binary.BigEndian.Uint16(in)
	if op == dpa.CreateObject {
		request, status := dpa.DecodePCCCreate(in, len(out))
		if status != 0 {
			return fail(status)
		}
		graph, err := m.resolvePCCResources(request)
		if err != nil {
			return fail(5)
		}
		if len(m.pccConfigs) >= 128 || m.nextPCCConfigID == ^uint32(0) {
			return fail(0xf)
		}
		resource := &pccConfigResource{owner: owner, request: request, resources: graph}
		if err := resource.slots.Apply(request.Control, request.Slot, request.Mode, request.ProbeConfiguration, func(slots [8]dpa.PCCSlot) error { return m.commitPCCConfig(resource, slots) }); err != nil {
			return fail(pccCommandStatus(err))
		}
		if m.pccConfigs == nil {
			m.pccConfigs = make(map[uint32]*pccConfigResource)
		}
		m.nextPCCConfigID++
		m.pccConfigs[m.nextPCCConfigID] = resource
		clear(out)
		binary.BigEndian.PutUint32(out[8:], m.nextPCCConfigID)
		return nil
	}
	id := binary.BigEndian.Uint32(in[8:])
	resource := m.pccConfigs[id]
	if resource == nil || resource.owner != owner {
		return fail(5)
	}
	if op == 0xa01 {
		request, status := dpa.DecodePCCModify(in, len(out))
		if status != 0 {
			return fail(status)
		}
		if resource.binding != nil {
			return fail(6)
		}
		if err := resource.slots.Apply(request.Control, request.Slot, request.Mode, request.ProbeConfiguration, func(slots [8]dpa.PCCSlot) error { return m.commitPCCConfig(resource, slots) }); err != nil {
			return fail(pccCommandStatus(err))
		}
		clear(out)
		return nil
	}
	if len(in) != 16 {
		return fail(0x50)
	}
	if in[4] != 0 || in[5] != 0 || binary.BigEndian.Uint32(in[12:]) != 0 {
		return fail(3)
	}
	if op == dpa.DestroyObject {
		if resource.binding != nil {
			resource.binding.close()
			outbox := m.dpaOutboxes[resource.outbox]
			if outbox.pcc == resource.binding {
				outbox.pcc = nil
				m.dpaOutboxes[resource.outbox] = outbox
			}
		}
		delete(m.pccConfigs, id)
		clear(out)
		return nil
	}
	if op != dpa.QueryObject || resource.binding == nil {
		return fail(2)
	}
	if len(out) < 48+4*resource.request.Capacity {
		return fail(0x51)
	}
	clear(out)
	out[24] = byte(dpa.PCCActive)
	if !m.pccConfigOperational(resource) {
		out[24] = byte(dpa.PCCError)
	}
	return nil
}

func pccCommandStatus(err error) byte {
	if errors.Is(err, dpa.ErrRange) {
		return 2
	}
	if errors.Is(err, dpa.ErrBusy) || errors.Is(err, dpa.ErrClosed) {
		return 6
	}
	if errors.Is(err, dpa.ErrLimit) {
		return 0xf
	}
	return 5
}

// Commit supports the default CCMAD slot, optionally with per-flow probe priority.
func (m *Model) commitPCCConfig(resource *pccConfigResource, slots [8]dpa.PCCSlot) error {
	if resource.binding != nil {
		return dpa.ErrBusy
	}
	if !slots[0].Present || slots[0].Mode != 0 || slots[0].Configuration & ^uint64(1<<52) != 0 {
		return dpa.ErrRange
	}
	for _, slot := range slots[1:] {
		if slot.Present {
			return dpa.ErrRange
		}
	}
	graph, err := m.resolvePCCResources(resource.request)
	if err != nil {
		return err
	}
	for _, cq := range graph.workers {
		if err := m.pccWorkerReady(resource.owner, graph.process, cq, true); err != nil {
			return err
		}
	}
	request := resource.request
	request.ProbeConfiguration = slots[0].Configuration
	outbox, binding, err := m.installPCCBinding(request)
	if err != nil {
		return err
	}
	resource.resources = graph
	resource.outbox, resource.binding = outbox, binding
	// Activating PCC is a hardware wakeup for its enabled workers. Host CQ
	// arming alone does not execute their initialization entry. In particular,
	// the command thread waits until worker zero finishes user initialization.
	// Supply a real activation notification, not a fabricated packet CQE.
	for _, cq := range graph.workers {
		if err := m.notifyDPAThread(resource.owner, cq.dpaThread); err != nil {
			return err
		}
	}
	return nil
}

func (m *Model) pccConfigOperational(resource *pccConfigResource) bool {
	binding := resource.binding
	if binding == nil || binding.closed || !binding.tableProvisioned || m.dpaOutboxes[resource.outbox].pcc != binding {
		return false
	}
	graph, err := m.resolvePCCResources(resource.request)
	if err != nil || graph.process != binding.process || graph.host != resource.resources.host || graph.device != resource.resources.device {
		return false
	}
	for id, cq := range resource.resources.workers {
		if graph.workers[id] != cq || m.pccWorkerReady(resource.owner, binding.process, cq, false) != nil {
			return false
		}
	}
	return true
}
