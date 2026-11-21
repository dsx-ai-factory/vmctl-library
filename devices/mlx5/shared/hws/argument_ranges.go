// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package hws

import (
	"fmt"
	"slices"
	"sort"
)

type argumentRange struct{ base, count uint32 }

// ArgumentRanges indexes aligned ARG allocations, rather than individual slots.
// The caller owns backing storage and must release an allocation only after its
// queue/action references have been removed. The zero value is ready for use.
type ArgumentRanges struct {
	ranges []argumentRange
	used   uint32
}

func (a *ArgumentRanges) Allocate(log byte) (uint32, bool) {
	return a.AllocateWithin(log, ArgumentSlots)
}

func (a *ArgumentRanges) AllocateWithin(log byte, limit uint32) (uint32, bool) {
	if log > 24 || limit == 0 || limit > 1<<24 || limit&(limit-1) != 0 || uint64(1)<<log > uint64(limit) {
		return 0, false
	}
	count := uint32(1) << log
	if a.used > limit || count > limit-a.used {
		return 0, false
	}
	base := count // Index zero is reserved; each allocation is count-aligned.
	at := 0
	for ; at < len(a.ranges); at++ {
		r := a.ranges[at]
		if base+count <= r.base {
			break
		}
		if base < r.base+r.count {
			base = (r.base + r.count + count - 1) &^ (count - 1)
		}
	}
	if base+count > 2*limit+1 {
		return 0, false
	}
	a.ranges = slices.Insert(a.ranges, at, argumentRange{base, count})
	a.used += count
	return base, true
}

// Base resolves either an allocation's first slot or any interior slot.
func (a *ArgumentRanges) Base(id uint32) (uint32, bool) {
	at := sort.Search(len(a.ranges), func(i int) bool { return a.ranges[i].base > id }) - 1
	if at < 0 {
		return 0, false
	}
	r := a.ranges[at]
	if id-r.base >= r.count {
		return 0, false
	}
	return r.base, true
}

// Release accepts only the first slot, never an interior alias.
func (a *ArgumentRanges) Release(base uint32) bool {
	at := sort.Search(len(a.ranges), func(i int) bool { return a.ranges[i].base >= base })
	if at == len(a.ranges) || a.ranges[at].base != base {
		return false
	}
	a.used -= a.ranges[at].count
	a.ranges = slices.Delete(a.ranges, at, at+1)
	return true
}
func (a *ArgumentRanges) Reset() { *a = ArgumentRanges{} }

// Restore reserves an exact saved allocation. It validates all geometry before
// publishing and never renumbers an ARG referenced by a programmed action.
func (a *ArgumentRanges) Restore(base, count uint32) error {
	return a.RestoreWithin(base, count, ArgumentSlots)
}

func (a *ArgumentRanges) RestoreWithin(base, count, limit uint32) error {
	if limit == 0 || limit > 1<<24 || limit&(limit-1) != 0 || count == 0 || count&(count-1) != 0 || count > limit || base == 0 || base%count != 0 || uint64(base)+uint64(count) > 2*uint64(limit)+1 || a.used > limit || count > limit-a.used {
		return fmt.Errorf("invalid saved HWS argument range base=%d count=%d", base, count)
	}
	at := sort.Search(len(a.ranges), func(i int) bool { return a.ranges[i].base >= base })
	if at > 0 && a.ranges[at-1].base+a.ranges[at-1].count > base || at < len(a.ranges) && base+count > a.ranges[at].base {
		return fmt.Errorf("overlapping saved HWS argument range base=%d count=%d", base, count)
	}
	a.ranges = slices.Insert(a.ranges, at, argumentRange{base, count})
	a.used += count
	return nil
}
