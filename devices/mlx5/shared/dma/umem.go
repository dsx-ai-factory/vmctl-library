// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package dma

type UMEM struct {
	Owner     uint16
	PageShift uint
	Offset    uint32
	Pages     []uint64
}

func (memory *UMEM) Extent(offset, size uint64) (uint64, bool) {
	if memory == nil || memory.PageShift < 12 || memory.PageShift > 30 {
		return 0, false
	}
	total := uint64(len(memory.Pages)) << memory.PageShift
	if offset > ^uint64(0)-uint64(memory.Offset) {
		return 0, false
	}
	start := offset + uint64(memory.Offset)
	return start, start <= total && size <= total-start
}

func (memory *UMEM) Ring(offset uint64, LogSize, LogStride uint, access uint64) (Ring, bool) {
	if memory == nil || memory.PageShift < 12 || memory.PageShift > 30 || LogSize > 15 || LogStride > 8 || LogSize+LogStride > 24 {
		return Ring{}, false
	}
	size := uint64(1) << (LogSize + LogStride)
	capacity := uint64(len(memory.Pages)) << memory.PageShift
	if offset > capacity || uint64(memory.Offset) > capacity-offset {
		return Ring{}, false
	}
	start := offset + uint64(memory.Offset)
	if size > capacity-start {
		return Ring{}, false
	}
	first, last := start>>memory.PageShift, (start+size-1)>>memory.PageShift
	r := Ring{PageShift: memory.PageShift, LogSize: LogSize, LogStride: LogStride, BaseOffset: start & ((uint64(1) << memory.PageShift) - 1)}
	for _, page := range memory.Pages[first : last+1] {
		if page&access != access {
			return Ring{}, false
		}
		r.Pages = append(r.Pages, page&^uint64(3))
	}
	return r, true
}

// Range validates all translated pages before any DMA is issued.
func (memory *UMEM) Range(offset, length, access uint64) bool {
	if memory == nil || memory.PageShift < 12 || memory.PageShift > 30 || offset > ^uint64(0)-length {
		return false
	}
	total := uint64(len(memory.Pages)) << memory.PageShift
	if offset > total || length > total-offset {
		return false
	}
	if length == 0 {
		return true
	}
	for _, page := range memory.Pages[offset>>memory.PageShift : ((offset+length-1)>>memory.PageShift)+1] {
		if page&access != access {
			return false
		}
	}
	return true
}
func (memory *UMEM) Transfer(bus Memory, offset uint64, data []byte, write bool) (bool, error) {
	access := uint64(1)
	if write {
		access = 2
	}
	if !memory.Range(offset, uint64(len(data)), access) {
		return false, nil
	}
	size := uint64(1) << memory.PageShift
	for len(data) > 0 {
		n := min(uint64(len(data)), size-(offset&(size-1)))
		address := (memory.Pages[offset>>memory.PageShift] &^ uint64(3)) + (offset & (size - 1))
		var err error
		if write {
			err = bus.Write(address, data[:n])
		} else {
			err = bus.Read(address, data[:n])
		}
		if err != nil {
			return false, err
		}
		offset += n
		data = data[n:]
	}
	return true, nil
}
