// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

// AllocatePages allocates real zeroed backing inside an adapter-defined heap
// window. Both page size and page count are explicit: FlexIO's DPA_MEM log count
// describes pages, not bytes. The adapter owns the window and wire-object map.
// Allocation checks process ownership, backing limits and all existing ELF/data
// mappings. Freeing uses Unmap with the exact returned base.
func (p *Processes) AllocatePages(owner uint16, id Handle, base, extent uint64, pageShift, logPages uint) (uint64, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	memory, err := p.lookup(owner, id)
	if err != nil {
		return 0, err
	}
	if pageShift < 6 || pageShift > 30 || logPages > 31 || pageShift+logPages >= 64 {
		return 0, ErrRange
	}
	size := uint64(1) << (pageShift + logPages)
	return memory.allocate(base, extent, size, uint64(1)<<pageShift)
}

func (s *Space) allocate(base, extent, size, alignment uint64) (uint64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return 0, ErrClosed
	}
	if extent == 0 || extent > ^uint64(0)-base || size == 0 || size > extent || alignment == 0 || alignment&(alignment-1) != 0 {
		return 0, ErrRange
	}
	if size > s.limit-s.used || len(s.regions) >= s.maxRegions {
		return 0, ErrLimit
	}
	end := base + extent
	align := func(v uint64) (uint64, bool) {
		if v > ^uint64(0)-(alignment-1) {
			return 0, false
		}
		return (v + alignment - 1) &^ (alignment - 1), true
	}
	candidate, ok := align(base)
	if !ok {
		return 0, ErrRange
	}
	// Every collision advances beyond at least one mapping. Rescan because
	// mappings are stored in insertion order, not address order.
	for steps := 0; steps <= len(s.regions); steps++ {
		if candidate > end || size > end-candidate {
			return 0, ErrLimit
		}
		moved := false
		for _, r := range s.regions {
			limit := r.base + uint64(len(r.data))
			if candidate < limit && r.base < candidate+size {
				candidate, ok = align(limit)
				if !ok {
					return 0, ErrLimit
				}
				moved = true
				break
			}
		}
		if moved {
			continue
		}
		if err := s.mapLocked(candidate, size, Readable|Writable, nil); err != nil {
			return 0, err
		}
		return candidate, nil
	}
	return 0, ErrLimit
}
