// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

// PCCFlowTags allocates software flow identities for one PCC table. The public
// CX9 worker uses low13 bits as the slot and upper19 as the generation. Start
// at generation one so zero-filled memory takes the worker's new-flow path.
// The device event loop serializes access. A retired slot may be reused only
// after its events and running worker accesses have been drained or revoked.
type PCCFlowTags struct {
	generations []uint32
	live        []bool
}

func NewPCCFlowTags(capacity int) (*PCCFlowTags, error) {
	if capacity < 1 || capacity > 8191 {
		return nil, ErrRange
	}
	return &PCCFlowTags{generations: make([]uint32, capacity), live: make([]bool, capacity)}, nil
}
func (f *PCCFlowTags) Allocate() (uint32, error) {
	for i, g := range f.generations {
		if f.live[i] || g == (1<<19)-1 {
			continue
		}
		f.generations[i]++
		f.live[i] = true
		return f.generations[i]<<13 | uint32(i+1), nil
	}
	return 0, ErrLimit
}
func (f *PCCFlowTags) Release(tag uint32) error {
	slot := int(tag&8191) - 1
	if slot < 0 || slot >= len(f.live) || !f.live[slot] || tag>>13 != f.generations[slot] {
		return ErrPermission
	}
	f.live[slot] = false
	return nil
}
