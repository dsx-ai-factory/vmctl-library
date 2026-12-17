// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dma"
)

// Outbox implements device-owned submission. Methods run under the process
// lifecycle lock and must not reenter Processes or retain memory. SubmitSend
// must validate QP ownership, consume actual WQEs and arrange real completions.
// A failed submission must leave the producer unconsumed so it can be retried.
type Outbox interface {
	Busy() (bool, error)
	SubmitSend(memory dma.Memory, qpn uint32, producer uint16) error
}

// CompletionOutbox is optional until an adapter implements actual CQ arming.
// Like Outbox, it runs under the process lock and must not reenter Processes.
type CompletionOutbox interface {
	ArmCQ(cqn, consumer uint32) error
}

// CongestionUpdate is the single-word PCC rate command emitted by the public
// CX9 worker. ReciprocalRate uses the public handler's Q16.16 reciprocal.
// The adapter must resolve Token to a live, owned event and apply the rate to
// its flow before returning success; an unknown or retired token must fail.
// Extended two-word commands are deliberately not accepted by this interface.
type CongestionUpdate struct {
	Token          uint16
	ReciprocalRate uint32
	Probe          bool
	ProbeSlot      uint8
}

type CongestionOutbox interface {
	ApplyCongestionUpdate(CongestionUpdate) error
}

// AttachOutbox installs the queue backend for an already owned UAR extension.
// Replacing a backend requires unbinding the resource and binding it again.
func (p *Processes) AttachOutbox(owner uint16, id Handle, extension uint16, backend Outbox) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, err := p.lookup(owner, id); err != nil {
		return err
	}
	binding, ok := p.entries[id].extensions[extension]
	if !ok || backend == nil {
		return ErrPermission
	}
	if binding.backend != nil {
		return ErrRange
	}
	binding.backend = backend
	p.entries[id].extensions[extension] = binding
	return nil
}

const outboxBase uint64 = 0x200000000
const outboxSize uint64 = 0x1000

type executionMemory interface {
	Read(uint64, []byte) error
	Write(uint64, []byte) error
	Fetch(uint64, []byte) error
	atomic(uint64, int, uint64, uint32) (uint64, error)
}
type processMemory struct {
	*Space
	processes *Processes
	id        Handle
	thread    *Thread
}

func touchesOutbox(address uint64, n int) bool {
	if address >= outboxBase {
		return address < outboxBase+outboxSize
	}
	return uint64(n) > outboxBase-address
}
func (m processMemory) backend() (Outbox, error) {
	t := m.thread
	binding, ok := m.processes.entries[m.id].extensions[t.SelectedUAR]
	if !t.HasSelectedUAR || !ok || t.selectedProcess != m.id || t.selectedMemory != m.Space || t.selectedBinding != binding.generation {
		return nil, ErrPermission
	}
	if t.outbox.selected {
		configuration, ok := m.processes.entries[m.id].outboxes[t.outbox.id]
		if !ok || configuration.generation != t.outbox.generation {
			return nil, ErrPermission
		}
		backend, ok := configuration.backends[t.SelectedUAR]
		if !ok || backend.extensionGeneration != binding.generation {
			return nil, ErrPermission
		}
		return backend.backend, nil
	}
	if len(m.processes.entries[m.id].outboxes) != 0 || binding.backend == nil {
		return nil, ErrPermission
	}
	return binding.backend, nil
}
func (m processMemory) Read(address uint64, data []byte) error {
	if hostWindowAccess(address, len(data)) {
		return m.transferWindow(address, data, false)
	}
	if windowConfigAccess(address, len(data)) {
		return ErrPermission
	}
	if !touchesOutbox(address, len(data)) {
		return m.Space.Read(address, data)
	}
	if address != outboxBase || len(data) != 8 {
		return ErrRange
	}
	backend, err := m.backend()
	if err != nil {
		return err
	}
	busy, err := backend.Busy()
	if err != nil {
		return err
	}
	var value uint64
	if busy {
		value = 1
	}
	binary.LittleEndian.PutUint64(data, value)
	return nil
}
func (m processMemory) Write(address uint64, data []byte) error {
	if hostWindowAccess(address, len(data)) {
		return m.transferWindow(address, data, true)
	}
	if windowConfigAccess(address, len(data)) {
		return m.configureWindow(address, data)
	}
	if !touchesOutbox(address, len(data)) {
		return m.Space.Write(address, data)
	}
	if (address != outboxBase+0x1c0 && address != outboxBase+0x100 && address != outboxBase+0x340) || len(data) != 8 {
		return ErrRange
	}
	backend, err := m.backend()
	if err != nil {
		return err
	}
	value := binary.LittleEndian.Uint64(data)
	if address == outboxBase+0x340 {
		const allowed uint64 = 0xffff000000000000 | 3<<36 | 1<<32 | 0xffffffff
		if value&^allowed != 0 {
			return ErrRange
		}
		congestion, ok := backend.(CongestionOutbox)
		if !ok {
			return ErrPermission
		}
		return congestion.ApplyCongestionUpdate(CongestionUpdate{Token: uint16(value >> 48), ReciprocalRate: uint32(value), Probe: value&(1<<32) != 0, ProbeSlot: uint8(value>>36) & 3})
	}
	if address == outboxBase+0x100 {
		// Public CQ HAL uses PACK with QPN first, CI second (opposite SEND).
		if uint32(value) > 0xffffff || value>>56 != 0 {
			return ErrRange
		}
		completion, ok := backend.(CompletionOutbox)
		if !ok {
			return ErrPermission
		}
		return completion.ArmCQ(uint32(value), uint32(value>>32))
	}
	// Public HAL packs low32 producer and high32 queue number. Reserved bits
	// are rejected, never silently truncated into another queue's identifier.
	if uint32(value) > 0xffff || value>>56 != 0 {
		return ErrRange
	}
	return backend.SubmitSend(m.Space, uint32(value>>32), uint16(value))
}
func (m processMemory) Fetch(address uint64, data []byte) error {
	if touchesOutbox(address, len(data)) || hostWindowAccess(address, len(data)) || windowConfigAccess(address, len(data)) {
		return ErrPermission
	}
	return m.Space.Fetch(address, data)
}
func (m processMemory) swap(address uint64, size int, value uint64) (uint64, error) {
	return m.atomic(address, size, value, 1)
}

func (m processMemory) atomic(address uint64, size int, value uint64, operation uint32) (uint64, error) {
	if touchesOutbox(address, size) || hostWindowAccess(address, size) || windowConfigAccess(address, size) {
		return 0, ErrPermission
	}
	return m.Space.atomic(address, size, value, operation)
}
