// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package dma

import (
	"encoding/binary"
	"errors"
)

// Ring stores only guest addresses. Every transfer returns through this
// function's PCI DMA context, including page and ring-boundary crossings.
type Ring struct {
	Pages                         []uint64
	BaseOffset                    uint64
	PageShift, LogSize, LogStride uint
}

func ParseRing(pas []byte, logPage, LogSize, LogStride uint) (Ring, bool) {
	r := Ring{PageShift: 12 + logPage, LogSize: LogSize, LogStride: LogStride}
	if logPage > 18 || LogSize > 15 || LogStride > 8 || LogSize+LogStride > 24 {
		return r, false
	}
	size := uint64(1) << (LogSize + LogStride)
	pageSize := uint64(1) << r.PageShift
	count := (size + pageSize - 1) / pageSize
	if uint64(len(pas)) != count*8 {
		return r, false
	}
	r.Pages = make([]uint64, count)
	for i := range r.Pages {
		address := binary.BigEndian.Uint64(pas[i*8:])
		if address == 0 || address&(pageSize-1) != 0 || address > ^uint64(0)-pageSize+1 {
			return Ring{}, false
		}
		r.Pages[i] = address
	}
	return r, true
}

func (r Ring) Transfer(memory Memory, offset uint64, data []byte, write bool) error {
	size := uint64(1) << (r.LogSize + r.LogStride)
	if r.PageShift > 30 || r.LogSize > 15 || r.LogStride > 8 || r.BaseOffset > ^uint64(0)-size {
		return errors.New("invalid mlx5 ring geometry")
	}
	if len(r.Pages) == 0 || r.BaseOffset+size > uint64(len(r.Pages))<<r.PageShift || uint64(len(data)) > size {
		return errors.New("mlx5 queue transfer exceeds its ring")
	}
	for len(data) > 0 {
		offset &= size - 1
		physicalOffset := offset + r.BaseOffset
		index := physicalOffset >> r.PageShift
		if index >= uint64(len(r.Pages)) {
			return errors.New("mlx5 ring page list is truncated")
		}
		address := r.Pages[index] + (physicalOffset & ((1 << r.PageShift) - 1))
		n := min(uint64(len(data)), (1<<r.PageShift)-(physicalOffset&((1<<r.PageShift)-1)), size-offset)
		var err error
		if write {
			err = memory.Write(address, data[:n])
		} else {
			err = memory.Read(address, data[:n])
		}
		if err != nil {
			return err
		}
		data = data[n:]
		offset += n
	}
	return nil
}
