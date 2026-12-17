// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

// Package dpa supplies device-process resources, ELF loading and bounded integer
// execution. It does not yet implement the complete FlexIO/DPA runtime interface.
package dpa

import (
	"encoding/binary"
	"errors"
	"sync"
)

// swap holds the address-space lock across the read and write, providing
// sequentially consistent AMOSWAP semantics for every aq/rl combination.
func (s *Space) swap(address uint64, size int, value uint64) (uint64, error) {
	return s.atomic(address, size, value, 1)
}

// atomic holds the address-space lock across read/modify/write. This provides
// stronger ordering than all RV acquire/release combinations.
func (s *Space) atomic(address uint64, size int, value uint64, operation uint32) (uint64, error) {
	if operation != 0 && operation != 1 && operation != 8 && operation != 12 {
		return 0, ErrRange
	}
	if (size != 4 && size != 8) || address%uint64(size) != 0 {
		return 0, ErrRange
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := s.window(address, size, Readable|Writable)
	if err != nil {
		return 0, err
	}
	if size == 4 {
		old := word(uint64(binary.LittleEndian.Uint32(data)))
		if operation == 0 {
			value += old
		}
		if operation == 8 {
			value |= old
		}
		if operation == 12 {
			value &= old
		}
		binary.LittleEndian.PutUint32(data, uint32(value))
		return old, nil
	}
	old := binary.LittleEndian.Uint64(data)
	if operation == 0 {
		value += old
	}
	if operation == 8 {
		value |= old
	}
	if operation == 12 {
		value &= old
	}
	binary.LittleEndian.PutUint64(data, value)
	return old, nil
}

type Permission uint8

const (
	Readable Permission = 1 << iota
	Writable
	Executable
)

var (
	ErrBusy       = errors.New("DPA resource is in use")
	ErrRange      = errors.New("invalid or unmapped DPA memory range")
	ErrPermission = errors.New("DPA memory permission denied")
	ErrLimit      = errors.New("DPA memory resource limit exceeded")
	ErrClosed     = errors.New("DPA address space is closed")
)

type region struct {
	base       uint64
	data       []byte
	permission Permission
}

// Space owns private device memory for one process. It satisfies dma.Memory.
// Callers must authorize process access before invoking it; addresses are not
// guest physical addresses. Limits are supplied by the device profile, not
// inferred from a firmware capability. The zero value permits no mappings.
type Space struct {
	mu          sync.RWMutex
	regions     []region
	limit, used uint64
	maxRegions  int
	closed      bool
}

func NewSpace(maxBytes uint64, maxRegions int) (*Space, error) {
	if maxBytes == 0 || maxBytes > uint64(^uint(0)>>1) || maxRegions <= 0 {
		return nil, ErrLimit
	}
	return &Space{limit: maxBytes, maxRegions: maxRegions}, nil
}

// Map initializes a nonoverlapping mapping with a private copy of initial and
// zeroes the remainder. No allocation or mutation occurs on validation failure.
// Ranges ending beyond the largest representable exclusive address are rejected.
func (s *Space) Map(base, size uint64, permission Permission, initial []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mapLocked(base, size, permission, initial)
}

func (s *Space) mapLocked(base, size uint64, permission Permission, initial []byte) error {
	if s.closed {
		return ErrClosed
	}
	if size == 0 || size > ^uint64(0)-base || uint64(len(initial)) > size {
		return ErrRange
	}
	if permission == 0 || permission & ^(Readable|Writable|Executable) != 0 {
		return ErrPermission
	}
	if len(s.regions) >= s.maxRegions || size > s.limit-s.used {
		return ErrLimit
	}
	for _, r := range s.regions {
		if base < r.base+uint64(len(r.data)) && r.base < base+size {
			return ErrRange
		}
	}
	data := make([]byte, int(size))
	copy(data, initial)
	s.regions = append(s.regions, region{base, data, permission})
	s.used += size
	return nil
}

// Unmap requires the exact mapping base and erases its backing memory.
func (s *Space) Unmap(base uint64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return ErrClosed
	}
	for i, r := range s.regions {
		if r.base == base {
			clear(r.data)
			s.used -= uint64(len(r.data))
			copy(s.regions[i:], s.regions[i+1:])
			s.regions[len(s.regions)-1] = region{}
			s.regions = s.regions[:len(s.regions)-1]
			return nil
		}
	}
	return ErrRange
}

// window requires the complete access to fit in one mapping. In particular,
// crossing adjacent mappings cannot partially modify memory or a read buffer.
// The caller holds mu for the entire access. Empty accesses still check mapping
// and permissions and must begin inside (not just past) the region.
func (s *Space) window(address uint64, size int, permission Permission) ([]byte, error) {
	if s.closed {
		return nil, ErrClosed
	}
	for _, r := range s.regions {
		if address < r.base {
			continue
		}
		offset := address - r.base
		if offset >= uint64(len(r.data)) || uint64(size) > uint64(len(r.data))-offset {
			continue
		}
		if r.permission&permission != permission {
			return nil, ErrPermission
		}
		return r.data[int(offset) : int(offset)+size], nil
	}
	return nil, ErrRange
}

func (s *Space) Read(address uint64, dst []byte) error {
	return s.read(address, dst, Readable)
}

// Fetch checks execute permission independently from data-read permission.
func (s *Space) Fetch(address uint64, dst []byte) error {
	return s.read(address, dst, Executable)
}

func (s *Space) read(address uint64, dst []byte, permission Permission) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	data, err := s.window(address, len(dst), permission)
	if err != nil {
		return err
	}
	copy(dst, data)
	return nil
}

func (s *Space) Write(address uint64, src []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := s.window(address, len(src), Writable)
	if err != nil {
		return err
	}
	copy(data, src)
	return nil
}

// Close permanently invalidates this process address space. A subsequent process
// needs a new Space, so references retained by old workers cannot reach it.
func (s *Space) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range s.regions {
		clear(r.data)
	}
	s.regions = nil
	s.used = 0
	s.closed = true
}
