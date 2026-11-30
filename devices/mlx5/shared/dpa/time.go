// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

// ClockFrequencyKHz describes the microsecond clock shared by PCC events,
// the public user-program timer and the adapter internal timer registers.
const ClockFrequencyKHz = 1000

// BindTimeSource supplies the public PCC timer's microsecond ticks from a
// monotonic adapter clock. The callback runs under the lifecycle lock; it must
// not reenter Processes. Binding is immutable for the process lifetime.
func (p *Processes) BindTimeSource(owner uint16, id Handle, source func() uint64) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, err := p.lookup(owner, id); err != nil {
		return err
	}
	entry := p.entries[id]
	if entry.exited {
		return ErrClosed
	}
	if source == nil {
		return ErrRange
	}
	if entry.timeSource != nil {
		return ErrBusy
	}
	entry.timeSource = source
	p.entries[id] = entry
	return nil
}
func (m processMemory) readTime() (uint64, error) {
	source := m.processes.entries[m.id].timeSource
	if source == nil {
		return 0, ErrPermission
	}
	return source(), nil
}
