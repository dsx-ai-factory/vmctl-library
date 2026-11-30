// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import "encoding/binary"

// HostWindow resolves each access against live registered memory. The adapter
// must enforce owner, PD, key version, permissions and the entire address range.
// Callbacks run under the process lock and must not reenter Processes.
type HostWindow interface {
	Read(key uint32, address uint64, dst []byte) error
	Write(key uint32, address uint64, src []byte) error
}
type windowBinding struct {
	backend    HostWindow
	generation uint64
}
type windowSelection struct {
	id              uint16
	generation      uint64
	key             uint32
	selected, keyed bool
}

func (p *Processes) BindWindow(owner uint16, id Handle, window uint16, backend HostWindow) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, err := p.lookup(owner, id); err != nil {
		return err
	}
	entry := p.entries[id]
	if entry.exited {
		return ErrClosed
	}
	if backend == nil {
		return ErrRange
	}
	if _, ok := entry.windows[window]; ok {
		return ErrRange
	}
	if len(entry.windows) >= 256 || p.nextWindowBinding == ^uint64(0) {
		return ErrLimit
	}
	if entry.windows == nil {
		entry.windows = make(map[uint16]windowBinding)
	}
	p.nextWindowBinding++
	entry.windows[window] = windowBinding{backend, p.nextWindowBinding}
	p.entries[id] = entry
	return nil
}
func (p *Processes) UnbindWindow(owner uint16, id Handle, window uint16) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, err := p.lookup(owner, id); err != nil {
		return err
	}
	if _, ok := p.entries[id].windows[window]; !ok {
		return ErrPermission
	}
	delete(p.entries[id].windows, window)
	return nil
}

const windowConfigBase uint64 = 0x200010000

func windowConfigAccess(address uint64, n int) bool {
	return address >= windowConfigBase && address < windowConfigBase+128 || address < windowConfigBase && uint64(n) > windowConfigBase-address
}
func hostWindowAccess(address uint64, n int) bool {
	return address>>63 != 0 || address < 1<<63 && uint64(n) > (1<<63)-address
}
func (m processMemory) configureWindow(address uint64, data []byte) error {
	if len(data) != 4 || address != windowConfigBase && address != windowConfigBase+64 {
		return ErrRange
	}
	selection := &m.thread.windows[(address-windowConfigBase)/64]
	if _, err := m.windowBackend(*selection); err != nil {
		return err
	}
	selection.key = binary.LittleEndian.Uint32(data)
	selection.keyed = true
	return nil
}
func (m processMemory) windowBackend(selection windowSelection) (HostWindow, error) {
	binding, ok := m.processes.entries[m.id].windows[selection.id]
	if !selection.selected || !ok || binding.generation != selection.generation || m.thread.executionMemory != m.Space || m.thread.executionProcess != m.id {
		return nil, ErrPermission
	}
	return binding.backend, nil
}
func (m processMemory) transferWindow(address uint64, data []byte, write bool) error {
	// HAL sets bit63 and selects window0/1 in bit60; lower60bits are host VA.
	if address>>60 != 8 && address>>60 != 9 {
		return ErrRange
	}
	offset := address & ((1 << 60) - 1)
	if uint64(len(data)) > (1<<60)-offset {
		return ErrRange
	}
	selection := m.thread.windows[(address>>60)&1]
	backend, err := m.windowBackend(selection)
	if err != nil {
		return err
	}
	if !selection.keyed {
		return ErrPermission
	}
	if write {
		return backend.Write(selection.key, offset, data)
	}
	return backend.Read(selection.key, offset, data)
}

// SetDefaultWindow binds slot zero for newly started threads. Existing threads
// keep their explicit selections. Revocation is checked on every access.
func (p *Processes) SetDefaultWindow(owner uint16, id Handle, window uint16) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, err := p.lookup(owner, id); err != nil {
		return err
	}
	entry := p.entries[id]
	if entry.exited {
		return ErrClosed
	}
	binding, ok := entry.windows[window]
	if !ok {
		return ErrPermission
	}
	entry.defaultWindow = windowSelection{id: window, generation: binding.generation, selected: true}
	p.entries[id] = entry
	return nil
}

// DecodeDefaultWindowModify decodes the public FlexIO single-field update
// (select mask2). Other masks remain unsupported rather than silently accepted.
func DecodeDefaultWindowModify(in []byte, outputSize int) (owner uint16, process uint32, window uint32, status byte) {
	return decodeProcessReferenceModify(in, outputSize, 2, 72)
}

// DecodeDefaultOutboxModify validates public modify mask8 (outbox at byte104).
func DecodeDefaultOutboxModify(in []byte, outputSize int) (uint16, uint32, uint32, byte) {
	return decodeProcessReferenceModify(in, outputSize, 8, 104)
}
func decodeProcessReferenceModify(in []byte, outputSize int, mask uint64, offset int) (owner uint16, process uint32, window uint32, status byte) {
	if len(in) != 272 {
		return 0, 0, 0, 0x50
	}
	if outputSize < 16 {
		return 0, 0, 0, 0x51
	}
	if binary.BigEndian.Uint16(in) != 0xa01 || binary.BigEndian.Uint16(in[6:]) != ProcessObject {
		return 0, 0, 0, 2
	}
	if binary.BigEndian.Uint64(in[16:]) != mask {
		return 0, 0, 0, 2
	}
	var fields [272]byte
	copy(fields[:], in)
	owner = binary.BigEndian.Uint16(in[2:])
	process = binary.BigEndian.Uint32(in[8:])
	window = binary.BigEndian.Uint32(in[offset:])
	clear(fields[:4])
	clear(fields[6:12])
	clear(fields[16:24])
	clear(fields[offset : offset+4])
	for _, b := range fields {
		if b != 0 {
			return 0, 0, 0, 3
		}
	}
	if window > 0xffff {
		return 0, 0, 0, 3
	}
	return owner, process, window, 0
}
