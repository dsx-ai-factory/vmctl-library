// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import "encoding/binary"

type threadAllocation struct {
	base          uint64
	context       uint64
	closed        bool
	affinityType  byte
	executionUnit uint16
}

// CreateThread allocates a real stack and runtime header in an adapter-owned
// address window. The host-owned 72-byte context must already be mapped; its
// contents may be populated after this call, before the first DUAR trigger.
// Thread creation never runs guest instructions or publishes a completion.
// Token is supplied by the adapter's owned UAR binding, not by the wire request.
func (p *Processes) CreateThread(owner uint16, id Handle, request ThreadCreate, base, extent, stackSize, token uint64) (*Thread, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	memory, err := p.lookup(owner, id)
	if err != nil {
		return nil, err
	}
	entry := p.entries[id]
	if entry.exited {
		return nil, ErrClosed
	}
	if request.Owner != owner || entry.heap == nil || entry.heap.wireID != request.Process {
		return nil, ErrPermission
	}
	if request.AffinityType > 1 || request.AffinityID >= VirtualExecutionUnits || request.AffinityType == 0 && request.AffinityID != 0 {
		return nil, ErrRange
	}
	if len(entry.threads) >= 256 {
		return nil, ErrLimit
	}
	if stackSize < 4096 || stackSize > 1<<20 || stackSize&4095 != 0 || request.Entry == 0 || request.Entry&1 != 0 || request.Context == 0 || request.Context&7 != 0 {
		return nil, ErrRange
	}
	// Runtime allocations cannot overlap the outbox/window register region or
	// the tagged host address aperture. This is a software placement constraint.
	if base >= outboxBase || extent > outboxBase-base {
		return nil, ErrRange
	}
	var code [2]byte
	if err := memory.Fetch(request.Entry, code[:]); err != nil {
		return nil, err
	}
	memory.mu.RLock()
	_, err = memory.window(request.Context, 72, Readable|Writable)
	memory.mu.RUnlock()
	if err != nil {
		return nil, err
	}
	allocation, err := memory.allocate(base, extent, stackSize+4096, 4096)
	if err != nil {
		return nil, err
	}
	header := allocation + stackSize
	var data [40]byte
	binary.LittleEndian.PutUint64(data[8:], token)
	binary.LittleEndian.PutUint64(data[32:], request.Context)
	if err := memory.Write(header, data[:]); err != nil {
		_ = memory.Unmap(allocation)
		return nil, err
	}
	// Bind once for the lifetime of this allocation. The serialized runtime
	// executes each slice on this logical unit, including after rescheduling.
	resource := &threadAllocation{base: allocation, context: request.Context, affinityType: request.AffinityType, executionUnit: request.AffinityID}
	t := &Thread{PC: request.Entry, executionMemory: memory, executionProcess: id, stopped: true, stopReason: ThreadWaiting, allocation: resource}
	t.X[2] = header // 16-byte aligned, stack grows down from the header boundary.
	t.X[4] = header
	t.X[10] = request.Argument
	t.startX, t.startPC = t.X, t.PC
	if entry.threads == nil {
		entry.threads = make(map[*threadAllocation]bool)
	}
	entry.threads[resource] = true
	p.entries[id] = entry
	return t, nil
}

// DestroyThread revokes all copies of its architectural state before releasing
// backing. The adapter must serialize state access and remove its wire object.
func (p *Processes) DestroyThread(owner uint16, id Handle, t *Thread) error {
	if t == nil {
		return ErrRange
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	memory, err := p.lookup(owner, id)
	if err != nil {
		return err
	}
	entry := p.entries[id]
	if t.executionMemory != memory || t.executionProcess != id || t.allocation == nil || !entry.threads[t.allocation] {
		return ErrPermission
	}
	if !entry.exited {
		if err := memory.Unmap(t.allocation.base); err != nil {
			return err
		}
	}
	t.allocation.closed = true
	delete(entry.threads, t.allocation)
	return nil
}
