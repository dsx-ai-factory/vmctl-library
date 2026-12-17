// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package dma

import (
	"encoding/binary"
	"fmt"
)

// MaxKLMEntries bounds both decoding and range expansion. It is an internal
// implementation bound, not a device capability advertisement.
const MaxKLMEntries = 512

// KLM references bytes in another memory key's virtual address space.
// Address is never a physical DMA address. The caller must validate the
// referenced key's current owner, protection domain, permissions and mapping.
type KLM struct {
	Key     uint32
	Address uint64
	Length  uint32
}

// DecodeKLM decodes a bounded wire list. Zero entries are alignment padding
// and may only follow live entries. Zero-length nonzero entries are rejected.
func DecodeKLM(wire []byte) ([]KLM, error) {
	if len(wire)%16 != 0 || len(wire)/16 > MaxKLMEntries {
		return nil, fmt.Errorf("invalid KLM list size: got %d bytes; expected a multiple of 16 up to %d", len(wire), MaxKLMEntries*16)
	}
	entries := make([]KLM, 0, len(wire)/16)
	padding := false
	for i := 0; i < len(wire); i += 16 {
		e := KLM{Length: binary.BigEndian.Uint32(wire[i : i+4]), Key: binary.BigEndian.Uint32(wire[i+4 : i+8]), Address: binary.BigEndian.Uint64(wire[i+8 : i+16])}
		if e == (KLM{}) {
			padding = true
			continue
		}
		if padding {
			return nil, fmt.Errorf("invalid KLM entry %d: live entry after padding", i/16)
		}
		if e.Length == 0 || e.Length > 1<<31 || e.Address > ^uint64(0)-uint64(e.Length) {
			return nil, fmt.Errorf("invalid KLM entry %d: address %#x, length %d", i/16, e.Address, e.Length)
		}
		entries = append(entries, e)
	}
	return entries, nil
}

// ResolveKLM expands an offset within the concatenated entries. It validates
// the entire list before returning any ranges; it performs no DMA and does
// not resolve nested keys. Key lifetime/ownership checks belong to the caller.
func ResolveKLM(entries []KLM, offset, length uint64) ([]KLM, error) {
	if len(entries) > MaxKLMEntries {
		return nil, fmt.Errorf("KLM entry limit exceeded: got %d, maximum %d", len(entries), MaxKLMEntries)
	}
	var total uint64
	for i, e := range entries {
		if e.Length == 0 || e.Length > 1<<31 || e.Address > ^uint64(0)-uint64(e.Length) {
			return nil, fmt.Errorf("invalid KLM entry %d: address %#x, length %d", i, e.Address, e.Length)
		}
		total += uint64(e.Length) // At most 512 entries of at most 2 GiB each.
	}
	if offset > total || length > total-offset {
		return nil, fmt.Errorf("KLM range exceeds list: offset %d, length %d, capacity %d", offset, length, total)
	}
	var ranges []KLM
	for _, e := range entries {
		if length == 0 {
			break
		}
		if offset >= uint64(e.Length) {
			offset -= uint64(e.Length)
			continue
		}
		n := min(length, uint64(e.Length)-offset)
		ranges = append(ranges, KLM{Key: e.Key, Address: e.Address + offset, Length: uint32(n)})
		length -= n
		offset = 0
	}
	return ranges, nil
}
