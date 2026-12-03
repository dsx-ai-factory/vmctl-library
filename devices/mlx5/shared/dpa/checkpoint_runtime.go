// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: MIT
package dpa

import (
	"fmt"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/checkpointgraph"
	"time"
)

// Function fields retain only configured/unconfigured state in the codec.
// Restored interpreters cannot execute until BindCheckpointRuntime replaces
// these markers with capabilities owned by the destination adapter.
func checkpointClockMarker(configured bool) (func() uint64, error) {
	if !configured {
		return nil, nil
	}
	return func() uint64 { return 0 }, nil
}
func checkpointPriorityMarker(configured bool) (func(PCCProbePriority) error, error) {
	if !configured {
		return nil, nil
	}
	return func(PCCProbePriority) error { return ErrPermission }, nil
}
func decodeCheckpointOutbox(g checkpointgraph.Decoder, id int) (Outbox, error) {
	if id == 0 {
		return nil, nil
	}
	value, err := g.LoadCapability("dpa.Outbox", id)
	if err != nil {
		return nil, err
	}
	backend, ok := value.(Outbox)
	if !ok {
		return nil, fmt.Errorf("invalid restored DPA outbox capability")
	}
	return backend, nil
}
func decodeCheckpointHostWindow(g checkpointgraph.Decoder, id int) (HostWindow, error) {
	if id == 0 {
		return nil, nil
	}
	value, err := g.LoadCapability("dpa.HostWindow", id)
	if err != nil {
		return nil, err
	}
	backend, ok := value.(HostWindow)
	if !ok {
		return nil, fmt.Errorf("invalid restored DPA host-window capability")
	}
	return backend, nil
}

// BindCheckpointRuntime runs on a detached graph before publication. Factory
// callbacks must only construct capabilities; they must not execute guest code
// or reenter Processes. Ordinary process binding remains immutable.
func (p *Processes) BindCheckpointRuntime(clock func() uint64, priority func(uint16, Handle) (func(PCCProbePriority) error, error)) error {
	if p == nil {
		return nil
	}
	p.mu.data.Lock()
	defer p.mu.data.Unlock()
	if !p.checkpointUnbound {
		return fmt.Errorf("DPA checkpoint runtime is already bound")
	}
	for id, entry := range p.entries {
		if entry.timeSource != nil {
			if clock == nil {
				return fmt.Errorf("missing restored DPA clock")
			}
			entry.timeSource = clock
		}
		if entry.pccTable != nil && entry.pccTable.priority != nil && entry.pccTable.priority.apply != nil {
			if priority == nil {
				return fmt.Errorf("missing restored PCC priority adapter")
			}
			apply, err := priority(entry.owner, id)
			if err != nil {
				return err
			}
			if apply == nil {
				return fmt.Errorf("missing restored PCC priority callback")
			}
			entry.pccTable.priority.apply = apply
		}
		p.entries[id] = entry
	}
	p.checkpointUnbound = false
	return nil
}

// CheckpointReady validates native-profile resource bounds and private address
// space topology without invoking DMA, user programs or adapter callbacks.
func (p *Processes) CheckpointReady() error {
	if p == nil {
		return nil
	}
	p.mu.data.Lock()
	defer p.mu.data.Unlock()
	if p.entries == nil || p.maxProcesses < 1 || p.maxProcesses > 8 || p.maxRegions < 1 || p.maxRegions > 256 || p.bytesPerProcess == 0 || p.bytesPerProcess > 64<<20 || len(p.entries) > p.maxProcesses || len(p.memoryObjects) > p.maxProcesses*p.maxRegions {
		return fmt.Errorf("invalid DPA process checkpoint budget")
	}
	spaces := map[*Space]bool{}
	allocations := map[*threadAllocation]bool{}
	dumems := map[uint32]bool{}
	for id, entry := range p.entries {
		if id == 0 || id > p.next || entry.owner == 0 || entry.memory == nil || spaces[entry.memory] || len(entry.threads) > 256 || len(entry.uars) > 256 || len(entry.extensions) > 256 || len(entry.outboxes) > 256 || len(entry.windows) > 256 {
			return fmt.Errorf("invalid DPA process checkpoint identity %d", id)
		}
		spaces[entry.memory] = true
		if err := entry.memory.checkpointReady(p.bytesPerProcess, p.maxRegions); err != nil {
			return fmt.Errorf("DPA process %d: %w", id, err)
		}
		for allocation, live := range entry.threads {
			if allocation == nil || !live || allocation.closed || allocations[allocation] || allocation.affinityType > 1 || allocation.executionUnit >= VirtualExecutionUnits {
				return fmt.Errorf("invalid DPA thread allocation in process %d", id)
			}
			allocations[allocation] = true
		}
		if entry.heap != nil {
			h := entry.heap
			if h.wireID == 0 || h.dumemID == 0 || h.dumemID > p.nextDUMEM || dumems[h.dumemID] || h.size == 0 || h.size > ^uint64(0)-h.base || h.pageShift < 6 || h.pageShift > 30 {
				return fmt.Errorf("invalid DPA heap in process %d", id)
			}
			dumems[h.dumemID] = true
		}
		for _, binding := range entry.extensions {
			if binding.generation == 0 || binding.generation > p.nextUARBinding {
				return fmt.Errorf("invalid DPA extension generation")
			}
		}
		for _, binding := range entry.windows {
			if binding.backend == nil || binding.generation == 0 || binding.generation > p.nextWindowBinding {
				return fmt.Errorf("invalid DPA window generation")
			}
		}
		for _, configuration := range entry.outboxes {
			if !entry.uars[configuration.uar] || configuration.generation == 0 || configuration.generation > p.nextOutboxBinding {
				return fmt.Errorf("invalid DPA outbox configuration")
			}
			for extension, binding := range configuration.backends {
				if binding.backend == nil || binding.extensionGeneration == 0 || binding.extensionGeneration > p.nextUARBinding {
					return fmt.Errorf("invalid DPA outbox extension %d", extension)
				}
			}
		}
	}
	for id, object := range p.memoryObjects {
		entry, ok := p.entries[object.process]
		if id == 0 || id > p.nextMemoryObject || !ok || entry.owner != object.owner || object.size == 0 || object.size > ^uint64(0)-object.address {
			return fmt.Errorf("invalid DPA memory object %d", id)
		}
	}
	return nil
}
func (s *Space) checkpointReady(limit uint64, regions int) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.limit != limit || s.maxRegions != regions || s.used > s.limit || len(s.regions) > s.maxRegions || s.closed && len(s.regions) != 0 {
		return fmt.Errorf("invalid DPA address-space budget")
	}
	var used uint64
	for i, r := range s.regions {
		size := uint64(len(r.data))
		if size == 0 || size > ^uint64(0)-r.base || r.permission == 0 || r.permission & ^(Readable|Writable|Executable) != 0 || size > s.limit-used {
			return fmt.Errorf("invalid DPA memory region %d", i)
		}
		used += size
		for _, other := range s.regions[:i] {
			if r.base < other.base+uint64(len(other.data)) && other.base < r.base+size {
				return fmt.Errorf("overlapping DPA memory region %d", i)
			}
		}
	}
	if used != s.used {
		return fmt.Errorf("DPA memory accounting mismatch: expected %d, actual %d", s.used, used)
	}
	return nil
}

// CheckpointDUMEM inspects the owned heap without entering the execution gate.
// Like DUMEM, it rejects missing, foreign, exited, or heapless processes. The
// adapter must quiesce its callbacks before relying on a stable checkpoint view.
func (p *Processes) CheckpointDUMEM(owner uint16, id Handle) (uint32, uint64, uint64, error) {
	if p == nil {
		return 0, 0, 0, ErrClosed
	}
	p.mu.data.Lock()
	defer p.mu.data.Unlock()
	return p.dumemLocked(owner, id)
}

// CheckpointOwner authenticates an adapter's saved wire-to-process mapping.
func (p *Processes) CheckpointOwner(id Handle) (uint16, error) {
	if p == nil {
		return 0, ErrClosed
	}
	p.mu.data.Lock()
	defer p.mu.data.Unlock()
	entry, ok := p.entries[id]
	if !ok {
		return 0, ErrPermission
	}
	return entry.owner, nil
}
func (p *Processes) CheckpointCount() int {
	if p == nil {
		return 0
	}
	p.mu.data.Lock()
	defer p.mu.data.Unlock()
	return len(p.entries)
}
func (p *PCCProbes) RebaseCheckpointClock(from, to time.Time) {
	if p == nil {
		return
	}
	for id, pending := range p.pending {
		pending.queued = checkpointgraph.Rebase(pending.queued, from, to)
		pending.sent = checkpointgraph.Rebase(pending.sent, from, to)
		p.pending[id] = pending
	}
}

// CheckpointThread validates architectural state against its exact process and
// allocation, including aliases retained by the cross-package checkpoint graph.
func (p *Processes) CheckpointThread(owner uint16, id Handle, t *Thread) error {
	if p == nil || t == nil {
		return fmt.Errorf("missing DPA thread")
	}
	p.mu.data.Lock()
	defer p.mu.data.Unlock()
	entry, ok := p.entries[id]
	if !ok || entry.owner != owner || t.executionMemory != entry.memory || t.executionProcess != id || t.allocation == nil || !entry.threads[t.allocation] || t.allocation.closed || t.stopReason > ThreadRetrigger || t.PC&1 != 0 || t.startPC&1 != 0 || t.X[0] != 0 || t.startX[0] != 0 {
		return fmt.Errorf("invalid DPA thread ownership or architecture")
	}
	if t.HasSelectedUAR && (t.selectedMemory != entry.memory || t.selectedProcess != id || t.selectedBinding == 0 || t.selectedBinding > p.nextUARBinding) {
		return fmt.Errorf("invalid DPA thread selected UAR")
	}
	return nil
}

// ValidateCheckpointCapabilities inspects adapter-owned capabilities without
// executing them. Callbacks must not call Processes while its lock is held.
func (p *Processes) ValidateCheckpointCapabilities(outbox func(uint16, Handle, Outbox) error, window func(uint16, Handle, HostWindow) error) error {
	if p == nil {
		return nil
	}
	p.mu.data.Lock()
	defer p.mu.data.Unlock()
	for id, entry := range p.entries {
		for _, config := range entry.outboxes {
			for _, binding := range config.backends {
				if err := outbox(entry.owner, id, binding.backend); err != nil {
					return err
				}
			}
		}
		for _, binding := range entry.windows {
			if err := window(entry.owner, id, binding.backend); err != nil {
				return err
			}
		}
	}
	return nil
}
