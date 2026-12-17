// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package dma

import (
	"bytes"
	"encoding/binary"

	"github.com/NVIDIA/vmctl/devices/mlx5/shared/protocol"
)

var umrFields = map[uint]string{
	0: "len", 1: "log_page_size", 6: "start_addr", 7: "pd", 8: "en_rinval", 9: "expected_sigerr_count", 12: "bsf_en", 13: "mkey_7_0", 14: "qpn", 17: "lr", 18: "lw", 19: "rr", 20: "rw", 21: "a", 23: "small_fence_on_rdma_read_response", 25: "relaxed_ordering_write", 29: "free", 47: "relaxed_ordering_read",
}

func (m Keys) Update(w []byte, pdExists func(uint32) bool, read func(uint32, uint64, []byte) (bool, error)) ([]byte, []uint64, bool, error) {
	if len(w) < 128 {
		return nil, nil, false, nil
	}
	key := binary.BigEndian.Uint32(w[12:16])
	id := key >> 8
	old := m.Contexts[id]
	Pages := m.Pages[id]
	if old == nil || Pages == nil || protocol.Get(old, "mkc", "mkey_7_0") != uint64(key&255) {
		return nil, nil, false, nil
	}
	flags := w[16]
	if flags&15 != 0 || flags&0x60 == 0x60 || flags&0x20 != 0 && protocol.Get(old, "mkc", "free") == 0 || flags&0x40 != 0 && protocol.Get(old, "mkc", "free") != 0 {
		return nil, nil, false, nil
	}
	mask := binary.BigEndian.Uint64(w[24:32])
	ctx := bytes.Clone(old)
	for bit, name := range umrFields {
		if mask&(uint64(1)<<bit) != 0 {
			protocol.Set(ctx, "mkc", name, protocol.Get(w[64:128], "mkc", name))
			mask &^= uint64(1) << bit
		}
	}
	if mask != 0 || !pdExists(protocol.Get32(ctx, "mkc", "pd")) || protocol.Get(ctx, "mkc", "log_page_size") < 12 || protocol.Get(ctx, "mkc", "log_page_size") > 30 || protocol.Get(ctx, "mkc", "length64") != 0 {
		return nil, nil, false, nil
	}
	count := uint64(binary.BigEndian.Uint16(w[20:22])) * 2
	offset := uint64(0)
	if flags&0x10 != 0 {
		offset = (uint64(binary.BigEndian.Uint32(w[32:36]))<<16 | uint64(binary.BigEndian.Uint16(w[22:24]))) * 2
	}
	// The kernel transfers MTTs in 64-byte units even when the key has
	// fewer entries. Permit only the final alignment padding; it must be
	// zero and must never extend the key's translation capacity.
	capacity := uint64(len(Pages))
	padded := (capacity + 7) &^ uint64(7)
	if offset > capacity || count > padded-offset {
		return nil, nil, false, nil
	}
	var data []byte
	if count != 0 {
		if flags&0x80 != 0 {
			if uint64(len(w)) < 128+count*8 {
				return nil, nil, false, nil
			}
			data = w[128 : 128+count*8]
		} else {
			if len(w) != 144 || uint64(binary.BigEndian.Uint32(w[128:132])) < count*8 {
				return nil, nil, false, nil
			}
			data = make([]byte, count*8)
			ok, err := read(binary.BigEndian.Uint32(w[132:136]), binary.BigEndian.Uint64(w[136:144]), data)
			if err != nil || !ok {
				return nil, nil, false, err
			}
		}
	}
	entries := min(count, capacity-offset)
	if !zero(data[entries*8:]) {
		return nil, nil, false, nil
	}
	next := append([]uint64(nil), Pages...)
	for i := uint64(0); i < entries; i++ {
		next[offset+i] = binary.BigEndian.Uint64(data[i*8:])
	}
	if protocol.Get(ctx, "mkc", "free") == 0 {
		start, length := protocol.Get(ctx, "mkc", "start_addr"), protocol.Get(ctx, "mkc", "len")
		shift := uint(protocol.Get(ctx, "mkc", "log_page_size"))
		size := uint64(1) << shift
		if length == 0 || start > ^uint64(0)-length || length > uint64(len(next))*size-(start&(size-1)) {
			return nil, nil, false, nil
		}
		n := ((start & (size - 1)) + length + size - 1) >> shift
		for _, p := range next[:n] {
			if p & ^uint64(3) == 0 || p&(size-1) & ^uint64(3) != 0 || p & ^uint64(3) > ^uint64(0)-size+1 {
				return nil, nil, false, nil
			}
		}
	}
	return ctx, next, true, nil
}
func zero(b []byte) bool {
	for _, v := range b {
		if v != 0 {
			return false
		}
	}
	return true
}
