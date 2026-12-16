// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: MIT
package dpa

// DUMEM describes the owned heap aperture used by device-memory keys. It does
// not allocate backing; DPA_MEM objects supply the actual mapped pages.
func (p *Processes) DUMEM(owner uint16, id Handle) (dumem uint32, base, size uint64, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.dumemLocked(owner, id)
}

func (p *Processes) dumemLocked(owner uint16, id Handle) (dumem uint32, base, size uint64, err error) {
	if _, err = p.lookup(owner, id); err != nil {
		return
	}
	entry := p.entries[id]
	if entry.exited {
		return 0, 0, 0, ErrClosed
	}
	if entry.heap == nil {
		return 0, 0, 0, ErrRange
	}
	return entry.heap.dumemID, entry.heap.base, entry.heap.size, nil
}

// dumemRange requires the lifecycle lock. IDs are never reused after teardown.
func (p *Processes) dumemRange(owner uint16, id uint32, offset, length uint64) (*Space, uint64, error) {
	for _, entry := range p.entries {
		if entry.owner != owner || entry.heap == nil || entry.heap.dumemID != id {
			continue
		}
		if entry.exited {
			return nil, 0, ErrClosed
		}
		heap := entry.heap
		if length == 0 || offset >= heap.size || length > heap.size-offset {
			return nil, 0, ErrRange
		}
		return entry.memory, heap.base + offset, nil
	}
	return nil, 0, ErrPermission
}

// DUMEMExtent validates registration bounds, including currently unallocated
// pages. Access to those pages still fails until they have real backing.
func (p *Processes) DUMEMExtent(owner uint16, id uint32, offset, length uint64) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	_, _, err := p.dumemRange(owner, id, offset, length)
	return err
}

// TransferDUMEM transfers through process mappings, never host physical DMA.
// Like Space accesses, the entire transfer must lie in one mapped region.
// Call from the serialized model, not a Run callback holding the process lock.
func (p *Processes) TransferDUMEM(owner uint16, id uint32, offset uint64, data []byte, write bool) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	memory, address, err := p.dumemRange(owner, id, offset, uint64(len(data)))
	if err != nil {
		return err
	}
	if write {
		return memory.Write(address, data)
	}
	return memory.Read(address, data)
}

// CheckDUMEM validates an actual mapped transfer without reading or modifying
// its contents. DUMEMExtent only checks the advertised heap extent; posted
// receive preflight also requires a live allocation with suitable permissions.
// Callers must serialize resource changes and revalidate before each write.
func (p *Processes) CheckDUMEM(owner uint16, id uint32, offset, length uint64, write bool) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if length > uint64(^uint(0)>>1) {
		return ErrRange
	}
	memory, address, err := p.dumemRange(owner, id, offset, length)
	if err != nil {
		return err
	}
	permission := Readable
	if write {
		permission = Writable
	}
	memory.mu.RLock()
	defer memory.mu.RUnlock()
	_, err = memory.window(address, int(length), permission)
	return err
}
