// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

type uarBinding struct {
	token, generation uint64
	backend           Outbox
}

// BindUARExtension attaches an adapter-validated UAR resource to a process.
// This is not a guest command: the adapter must first establish resource
// ownership and remove the binding when that resource is destroyed.
func (p *Processes) BindUARExtension(owner uint16, id Handle, extension uint16, token uint64) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, err := p.lookup(owner, id); err != nil {
		return err
	}
	entry := p.entries[id]
	if entry.exited {
		return ErrClosed
	}
	if _, exists := entry.extensions[extension]; exists {
		return ErrRange
	}
	if len(entry.extensions) >= 256 || p.nextUARBinding == ^uint64(0) {
		return ErrLimit
	}
	if entry.extensions == nil {
		entry.extensions = make(map[uint16]uarBinding)
	}
	p.nextUARBinding++
	entry.extensions[extension] = uarBinding{token: token, generation: p.nextUARBinding}
	p.entries[id] = entry
	return nil
}

func (p *Processes) UnbindUARExtension(owner uint16, id Handle, extension uint16) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, err := p.lookup(owner, id); err != nil {
		return err
	}
	if _, exists := p.entries[id].extensions[extension]; !exists {
		return ErrRange
	}
	delete(p.entries[id].extensions, extension)
	return nil
}

// SelectedUARExtension checks live authorization at the outbox access, including
// revocation after a successful selection. Selection alone never submits work.
func (p *Processes) SelectedUARExtension(owner uint16, id Handle, thread *Thread) (uint16, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, err := p.lookup(owner, id); err != nil {
		return 0, err
	}
	if thread == nil || !thread.HasSelectedUAR {
		return 0, ErrPermission
	}
	binding, exists := p.entries[id].extensions[thread.SelectedUAR]
	if !exists || thread.selectedProcess != id || thread.selectedMemory != p.entries[id].memory || thread.selectedBinding != binding.generation {
		return 0, ErrPermission
	}
	return thread.SelectedUAR, nil
}
