// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import "encoding/binary"

type heapBinding struct {
	wireID     uint32
	dumemID    uint32
	base, size uint64
	pageShift  uint
}
type memoryObject struct {
	owner   uint16
	process Handle
	address uint64
	size    uint64
}

// BindHeap connects an adapter-created process wire ID to its real address
// space. The adapter must allocate unique IDs and report this exact heap window
// in process capabilities/query replies. Rebinding a live heap is rejected.
func (p *Processes) BindHeap(owner uint16, id Handle, wireID uint32, base, size uint64, pageShift uint) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, err := p.lookup(owner, id); err != nil {
		return err
	}
	entry := p.entries[id]
	if entry.exited {
		return ErrClosed
	}
	if wireID == 0 || pageShift < 6 || pageShift > 30 || size == 0 || size > ^uint64(0)-base || base&((1<<pageShift)-1) != 0 || size&((1<<pageShift)-1) != 0 {
		return ErrRange
	}
	if entry.heap != nil {
		return ErrRange
	}
	for _, other := range p.entries {
		if other.heap != nil && other.heap.wireID == wireID {
			return ErrRange
		}
	}
	if p.nextDUMEM == ^uint32(0) {
		return ErrLimit
	}
	p.nextDUMEM++
	entry.heap = &heapBinding{wireID: wireID, dumemID: p.nextDUMEM, base: base, size: size, pageShift: pageShift}
	p.entries[id] = entry
	return nil
}

// MemoryCommand implements plain public FlexIO DPA_MEM objects. Recoverable
// dump-to-MR allocations remain unsupported. Success always refers to actual
// mapped backing. Failure leaves output untouched and consumes no object ID.
func (p *Processes) MemoryCommand(owner uint16, in, out []byte) byte {
	request, status := DecodeRequest(in, len(out))
	if status != 0 {
		return status
	}
	if request.Kind != MemoryObject {
		return 2
	}
	if request.UID != owner {
		return 3
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if request.Opcode != CreateObject {
		object, ok := p.memoryObjects[request.ID]
		if !ok || object.owner != owner {
			return 5
		}
		entry, ok := p.entries[object.process]
		if !ok || entry.owner != owner || entry.exited {
			return 5
		}
		if request.Opcode == DestroyObject {
			for thread := range entry.threads {
				if !thread.closed && thread.context >= object.address && thread.context-object.address < object.size {
					return 6
				}
			}

			if err := entry.memory.Unmap(object.address); err != nil {
				return 5
			}
			delete(p.memoryObjects, request.ID)
			clear(out[:16])
			return 0
		}
		clear(out[:80])
		binary.BigEndian.PutUint64(out[40:], object.address)
		return 0
	}
	context := request.Context
	wireProcess := binary.BigEndian.Uint32(context[16:20])
	logPages := uint(context[23] & 31)
	clear(context[16:20])
	context[23] &^= 31
	for _, v := range context {
		if v != 0 {
			return 3
		}
	}
	var id Handle
	var entry process
	for handle, candidate := range p.entries {
		if candidate.owner == owner && !candidate.exited && candidate.heap != nil && candidate.heap.wireID == wireProcess {
			id, entry = handle, candidate
			break
		}
	}
	if id == 0 {
		return 5
	}
	if p.nextMemoryObject == ^uint32(0) {
		return 0xf
	}
	heap := entry.heap
	if heap.pageShift+logPages >= 64 {
		return 3
	}
	if uint64(1)<<(heap.pageShift+logPages) > heap.size {
		return 0xf
	}
	address, err := entry.memory.allocate(heap.base, heap.size, uint64(1)<<(heap.pageShift+logPages), uint64(1)<<heap.pageShift)
	if err != nil {
		if err == ErrLimit {
			return 0xf
		}
		return 3
	}
	if p.memoryObjects == nil {
		p.memoryObjects = make(map[uint32]memoryObject)
	}
	p.nextMemoryObject++
	p.memoryObjects[p.nextMemoryObject] = memoryObject{owner, id, address, uint64(1) << (heap.pageShift + logPages)}
	clear(out[:16])
	binary.BigEndian.PutUint32(out[8:], p.nextMemoryObject)
	return 0
}
func (p *Processes) forgetMemoryObjects(id Handle) {
	for key, object := range p.memoryObjects {
		if object.process == id {
			delete(p.memoryObjects, key)
		}
	}
}
