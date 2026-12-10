// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"

	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dma"
)

const userMemoryLimit = 256

type userMemory struct {
	owner     uint16
	PageShift uint
	offset    uint32
	Pages     []uint64
}

func (m *Model) userMemoryCommand(op uint16, in, out []byte) error {
	if len(out) < 16 {
		m.resourceFailure(out, 0x51)
		return nil
	}
	if !m.initialized {
		m.resourceFailure(out, 4)
		return nil
	}
	uid := binary.BigEndian.Uint16(in[2:4])
	if uid == 0 || !m.userContexts[uid] {
		m.resourceFailure(out, 3)
		return nil
	}
	if op == 0xa0a {
		if len(in) != 16 || !allZero(in[4:8]) || in[8] != 0 || !allZero(in[12:]) {
			m.resourceFailure(out, 3)
			return nil
		}
		id := binary.BigEndian.Uint32(in[8:12])
		memory := m.userMemory[id]
		if memory == nil || memory.owner != uid {
			m.resourceFailure(out, 5)
			return nil
		}

		for _, qp := range m.rdmaQPs {
			if qp.hostRingUMEM == id || qp.hostDoorbellUMEM == id {
				m.resourceFailure(out, 6)
				return nil
			}
		}
		for _, key := range m.registeredKeys {
			if !key.device && key.memory == id {
				m.resourceFailure(out, 6)
				return nil
			}
		}
		for _, cq := range m.cqs {
			if cq.umem == id || cq.doorbellUMEM == id {
				m.resourceFailure(out, 6)
				return nil
			}
		}
		for _, obj := range m.objects {
			if obj.umem == id || obj.doorbellUMEM == id || obj.nonWire && (obj.queueMemory == id || obj.doorbellMemory == id) {
				m.resourceFailure(out, 6)
				return nil
			}
		}
		delete(m.userMemory, id)
		return nil
	}
	if len(in) < 56 {
		m.resourceFailure(out, 0x50)
		return nil
	}

	count := binary.BigEndian.Uint64(in[40:48])
	shift := uint(in[35]) + 12
	offset := binary.BigEndian.Uint32(in[36:40])
	if !allZero(in[4:35]) || in[35] > 18 || count == 0 || count > uint64(m.resourceLimit("max_umem_pages", 4096)) ||
		uint64(len(in))-48 != count*8 || uint64(offset) >= uint64(1)<<shift {
		m.resourceFailure(out, 3)
		return nil
	}
	Pages := make([]uint64, count)
	for i := range Pages {
		page := binary.BigEndian.Uint64(in[48+i*8 : 56+i*8])
		base := page &^ uint64(3)
		if page&3 == 0 || base&((uint64(1)<<shift)-1) != 0 || base > ^uint64(0)-(uint64(1)<<shift) {
			m.resourceFailure(out, 3)
			return nil
		}
		Pages[i] = page
	}
	for id := uint32(1); id <= m.resourceLimit("max_umem", userMemoryLimit); id++ {
		if m.userMemory[id] == nil {
			m.userMemory[id] = &userMemory{owner: uid, PageShift: shift, offset: offset, Pages: Pages}
			binary.BigEndian.PutUint32(out[8:12], id)
			return nil
		}
	}
	m.resourceFailure(out, 0xf)
	return nil
}

func (m *Model) userRing(uid uint16, id uint32, offset uint64, LogSize, LogStride uint, access uint64) (dmaRing, bool) {
	memory := m.userMemory[id]
	if memory == nil || memory.owner != uid {
		return dmaRing{}, false
	}
	return memory.mapping().Ring(offset, LogSize, LogStride, access)
}

func (memory *userMemory) mapping() *dma.UMEM {
	return &dma.UMEM{Owner: memory.owner, PageShift: memory.PageShift, Offset: memory.offset, Pages: memory.Pages}
}
