// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package dma

import "github.com/NVIDIA/vmctl/devices/mlx5/shared/protocol"

// Keys borrows live contexts/translations owned by a device. No state is cached,
// so invalidation and permission changes take effect before the next transfer.
type Keys struct {
	Contexts map[uint32][]byte
	Pages    map[uint32][]uint64
}

func (m Keys) Allows(key, pd uint32, write bool) bool {
	ctx := m.Contexts[key>>8]
	// This backend implements physical and MTT addressing only. Extended modes
	// (including public FlexIO DUMEM mode8) require their own address-space
	// resolver and must never fall through to guest physical memory.
	if protocol.Get(ctx, "mkc", "access_mode_4_2") != 0 || protocol.Get(ctx, "mkc", "access_mode_1_0") > 1 {
		return false
	}
	if ctx == nil || protocol.Get(ctx, "mkc", "free") != 0 || protocol.Get(ctx, "mkc", "mkey_7_0") != uint64(key&255) || protocol.Get(ctx, "mkc", "pd") != uint64(pd) {
		return false
	}
	permission := "lr"
	if write {
		permission = "lw"
	}
	return protocol.Get(ctx, "mkc", permission) != 0
}

func (m Keys) Range(key, pd uint32, address, length uint64, write bool) bool {
	if !m.Allows(key, pd, write) || address > ^uint64(0)-length {
		return false
	}
	ctx := m.Contexts[key>>8]
	if protocol.Get(ctx, "mkc", "access_mode_1_0") == 0 && protocol.Get(ctx, "mkc", "length64") != 0 {
		return true
	}
	start, size := protocol.Get(ctx, "mkc", "start_addr"), protocol.Get(ctx, "mkc", "len")
	if address < start || address-start > size || length > size-(address-start) {
		return false
	}
	if length == 0 || protocol.Get(ctx, "mkc", "access_mode_1_0") == 0 {
		return true
	}
	shift := uint(protocol.Get(ctx, "mkc", "log_page_size"))
	if shift < 12 || shift > 30 {
		return false
	}
	pageSize := uint64(1) << shift
	first := (address - (start & ^(pageSize - 1))) >> shift
	last := (address - (start & ^(pageSize - 1)) + length - 1) >> shift
	Pages := m.Pages[key>>8]
	if last >= uint64(len(Pages)) {
		return false
	}
	access := uint64(1)
	if write {
		access = 2
	}
	for _, p := range Pages[first : last+1] {
		if p&access == 0 {
			return false
		}
	}
	return true
}

func (m Keys) Transfer(memory Memory, key, pd uint32, address uint64, data []byte, write bool) (bool, error) {
	if !m.Range(key, pd, address, uint64(len(data)), write) {
		return false, nil
	}
	ctx := m.Contexts[key>>8]
	for len(data) > 0 {
		physical, n := address, len(data)
		if protocol.Get(ctx, "mkc", "access_mode_1_0") == 1 {
			shift := uint(protocol.Get(ctx, "mkc", "log_page_size"))
			size := uint64(1) << shift
			base := protocol.Get(ctx, "mkc", "start_addr") & ^(size - 1)
			physical = (m.Pages[key>>8][(address-base)>>shift] & ^uint64(3)) + (address & (size - 1))
			n = int(min(uint64(n), size-(address&(size-1)))) // #nosec G115 -- min is bounded by the nonnegative slice length n.
		}
		var err error
		if write {
			err = memory.Write(physical, data[:n])
		} else {
			err = memory.Read(physical, data[:n])
		}
		if err != nil {
			return false, err
		}
		data = data[n:]
		address += uint64(n)
	}
	return true, nil
}
