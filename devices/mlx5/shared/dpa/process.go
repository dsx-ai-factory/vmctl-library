// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

// Handle identifies a software process resource, not a firmware object ID.
// Models must maintain their own wire-ID mapping and authenticate owner IDs.
type Handle uint64

type process struct {
	pccTable      *pccTable
	timeSource    func() uint64
	codeBase      uint64
	hasImage      bool
	uars          map[uint32]bool
	outboxes      map[uint16]outboxConfiguration
	defaultOutbox outboxSelection
	threads       map[*threadAllocation]bool
	owner         uint16
	memory        *Space
	entry         uint64
	// Adapter-created UAR extension bindings; never inferred from guest code.
	extensions    map[uint16]uarBinding
	windows       map[uint16]windowBinding
	defaultWindow windowSelection
	exited        bool
	status        byte
	heap          *heapBinding
}

// Processes owns bounded process address spaces. A process here is a memory
// container, not an executing DPA thread. No running/ACTIVE state is implied.
// Handles are never reused, including after Reset, so stale work cannot reach
// replacement processes. All access is checked under the lifecycle lock.
type Processes struct {
	mu                       processMutex
	checkpointUnbound        bool
	entries                  map[Handle]process
	next                     Handle
	nextUARBinding           uint64
	nextWindowBinding        uint64
	nextOutboxBinding        uint64
	nextMemoryObject         uint32
	nextDUMEM                uint32
	memoryObjects            map[uint32]memoryObject
	maxProcesses, maxRegions int
	bytesPerProcess          uint64
}

// NewProcesses reserves a fixed byte budget per admitted process. The product
// maxProcesses*bytesPerProcess must fit totalBytes; this bounds aggregate backing
// allocation without having individual spaces compete for a mutable budget.
func NewProcesses(maxProcesses, maxRegions int, bytesPerProcess, totalBytes uint64) (*Processes, error) {
	if maxProcesses <= 0 || bytesPerProcess == 0 || uint64(maxProcesses) > totalBytes/bytesPerProcess {
		return nil, ErrLimit
	}
	if _, err := NewSpace(bytesPerProcess, maxRegions); err != nil {
		return nil, err
	}
	return &Processes{entries: make(map[Handle]process), maxProcesses: maxProcesses, maxRegions: maxRegions, bytesPerProcess: bytesPerProcess}, nil
}

func (p *Processes) Create(owner uint16) (Handle, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.entries) >= p.maxProcesses || p.next == ^Handle(0) {
		return 0, ErrLimit
	}
	memory, err := NewSpace(p.bytesPerProcess, p.maxRegions)
	if err != nil {
		return 0, err
	}
	p.next++
	p.entries[p.next] = process{owner: owner, memory: memory}
	return p.next, nil
}

// CreateImage validates, links and loads the supplied executable before
// publishing its handle. On failure it consumes neither a slot nor a handle.
// Loading does not start a thread or imply that PCC initialization has run.
func (p *Processes) CreateImage(owner uint16, program []byte, libraries map[string][]byte) (Handle, uint64, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.entries) >= p.maxProcesses || p.next == ^Handle(0) {
		return 0, 0, ErrLimit
	}
	image, err := LoadImage(program, libraries, p.bytesPerProcess, p.maxRegions)
	if err != nil {
		return 0, 0, err
	}
	p.next++
	p.entries[p.next] = process{owner: owner, memory: image.memory, entry: image.entry, codeBase: image.codeBase, hasImage: true}
	return p.next, image.entry, nil
}

// lookup intentionally returns the same error for absent and foreign handles.
func (p *Processes) lookup(owner uint16, id Handle) (*Space, error) {
	entry, ok := p.entries[id]
	if !ok || entry.owner != owner {
		return nil, ErrPermission
	}
	return entry.memory, nil
}

func (p *Processes) Destroy(owner uint16, id Handle) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	memory, err := p.lookup(owner, id)
	if err != nil {
		return err
	}
	memory.Close()
	p.forgetMemoryObjects(id)
	delete(p.entries, id)
	return nil
}

// DestroyOwner revokes all resources when the model destroys a user context.
func (p *Processes) DestroyOwner(owner uint16) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for id, entry := range p.entries {
		if entry.owner == owner {
			entry.memory.Close()
			p.forgetMemoryObjects(id)
			delete(p.entries, id)
		}
	}
}

// Reset revokes all resources but preserves the monotonically increasing handle
// counter. Keep this manager instance across model reloads to retain that fence.
func (p *Processes) Reset() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for id, entry := range p.entries {
		entry.memory.Close()
		p.forgetMemoryObjects(id)
		delete(p.entries, id)
	}
}

func (p *Processes) Map(owner uint16, id Handle, base, size uint64, permission Permission, initial []byte) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	memory, err := p.lookup(owner, id)
	if err != nil {
		return err
	}
	return memory.Map(base, size, permission, initial)
}

func (p *Processes) Unmap(owner uint16, id Handle, base uint64) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	memory, err := p.lookup(owner, id)
	if err != nil {
		return err
	}
	if p.entries[id].pccTable != nil && (base == p.entries[id].pccTable.base || base == p.entries[id].pccTable.hint) {
		return ErrBusy
	}
	if table := p.entries[id].pccTable; table != nil && table.priority != nil {
		q := table.priority
		if base == q.meta || base == q.sq || base == q.cq {
			return ErrBusy
		}
	}
	return memory.Unmap(base)
}

func (p *Processes) Read(owner uint16, id Handle, address uint64, dst []byte) error {
	return p.access(owner, id, address, dst, Readable)
}

func (p *Processes) Write(owner uint16, id Handle, address uint64, src []byte) error {
	return p.access(owner, id, address, src, Writable)
}

func (p *Processes) Fetch(owner uint16, id Handle, address uint64, dst []byte) error {
	return p.access(owner, id, address, dst, Executable)
}

func (p *Processes) access(owner uint16, id Handle, address uint64, data []byte, permission Permission) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	memory, err := p.lookup(owner, id)
	if err != nil {
		return err
	}
	switch permission {
	case Writable:
		return memory.Write(address, data)
	case Executable:
		return memory.Fetch(address, data)
	default:
		return memory.Read(address, data)
	}
}

// HasOwner includes exited processes until their wire objects are destroyed.
func (p *Processes) HasOwner(owner uint16) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, entry := range p.entries {
		if entry.owner == owner {
			return true
		}
	}
	return false
}
