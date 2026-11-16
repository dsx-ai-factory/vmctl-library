// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

type configuredBackend struct {
	backend             Outbox
	extensionGeneration uint64
}
type outboxConfiguration struct {
	uar        uint32
	generation uint64
	backends   map[uint16]configuredBackend
}
type outboxSelection struct {
	id         uint16
	generation uint64
	selected   bool
}

// BindUAR records an adapter-owned DPA_UAR object, distinct from device IDs.
func (p *Processes) BindUAR(owner uint16, id Handle, uar uint32) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, err := p.lookup(owner, id); err != nil {
		return err
	}
	entry := p.entries[id]
	if entry.exited {
		return ErrClosed
	}
	if uar == 0 || entry.uars[uar] {
		return ErrRange
	}
	if len(entry.uars) >= 256 {
		return ErrLimit
	}
	if entry.uars == nil {
		entry.uars = make(map[uint32]bool)
	}
	entry.uars[uar] = true
	p.entries[id] = entry
	return nil
}
func (p *Processes) UnbindUAR(owner uint16, id Handle, uar uint32) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, err := p.lookup(owner, id); err != nil {
		return err
	}
	entry := p.entries[id]
	if !entry.uars[uar] {
		return ErrPermission
	}
	for _, configuration := range entry.outboxes {
		if configuration.uar == uar {
			return ErrBusy
		}
	}
	delete(entry.uars, uar)
	return nil
}

// BindOutboxConfiguration binds only resource identity; it cannot submit work
// until a real device backend has been attached for the selected extension.
func (p *Processes) BindOutboxConfiguration(owner uint16, id Handle, configuration uint16, uar uint32) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, err := p.lookup(owner, id); err != nil {
		return err
	}
	entry := p.entries[id]
	if entry.exited {
		return ErrClosed
	}
	if !entry.uars[uar] {
		return ErrPermission
	}
	if _, ok := entry.outboxes[configuration]; ok {
		return ErrRange
	}
	if len(entry.outboxes) >= 256 || p.nextOutboxBinding == ^uint64(0) {
		return ErrLimit
	}
	p.nextOutboxBinding++
	if entry.outboxes == nil {
		entry.outboxes = make(map[uint16]outboxConfiguration)
	}
	entry.outboxes[configuration] = outboxConfiguration{uar: uar, generation: p.nextOutboxBinding, backends: make(map[uint16]configuredBackend)}
	p.entries[id] = entry
	return nil
}
func (p *Processes) UnbindOutboxConfiguration(owner uint16, id Handle, configuration uint16) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, err := p.lookup(owner, id); err != nil {
		return err
	}
	if _, ok := p.entries[id].outboxes[configuration]; !ok {
		return ErrPermission
	}
	delete(p.entries[id].outboxes, configuration)
	return nil
}
func (p *Processes) AttachConfiguredOutbox(owner uint16, id Handle, configuration, device uint16, backend Outbox) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, err := p.lookup(owner, id); err != nil {
		return err
	}
	entry := p.entries[id]
	if entry.exited {
		return ErrClosed
	}
	binding, ok := entry.outboxes[configuration]
	if !ok || backend == nil {
		return ErrPermission
	}
	if _, ok := entry.extensions[device]; !ok {
		return ErrPermission
	}
	if _, ok := binding.backends[device]; ok {
		return ErrRange
	}
	binding.backends[device] = configuredBackend{backend, entry.extensions[device].generation}
	return nil
}
func (p *Processes) SetDefaultOutbox(owner uint16, id Handle, configuration uint16) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, err := p.lookup(owner, id); err != nil {
		return err
	}
	entry := p.entries[id]
	if entry.exited {
		return ErrClosed
	}
	binding, ok := entry.outboxes[configuration]
	if !ok {
		return ErrPermission
	}
	entry.defaultOutbox = outboxSelection{configuration, binding.generation, true}
	p.entries[id] = entry
	return nil
}

// initializePrimaryOutbox pins the primary device extension for a thread's
// first execution with a host-configured default outbox. Public PCC startup
// writes its message stream through that default before calling the extension
// selector. Explicit selections and resumed threads retain their generation;
// revoking and recreating an extension must never silently authorize old state.
// The caller holds the process lifecycle lock.
func (p *Processes) initializePrimaryOutbox(id Handle, t *Thread) {
	if t.Retired != 0 || t.HasSelectedUAR || !t.outbox.selected {
		return
	}
	entry := p.entries[id]
	configuration, ok := entry.outboxes[t.outbox.id]
	if !ok || configuration.generation != t.outbox.generation {
		return
	}
	binding, ok := entry.extensions[0]
	backend, configured := configuration.backends[0]
	if !ok || !configured || backend.backend == nil || backend.extensionGeneration != binding.generation {
		return
	}
	t.SelectedUAR, t.HasSelectedUAR = 0, true
	t.selectedProcess, t.selectedMemory, t.selectedBinding = id, entry.memory, binding.generation
}
