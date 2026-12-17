// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dma"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
)

func (m *Model) indirectKeyCreate(uid uint16, in, out []byte) error {
	if len(in) < 272 || !allZero(in[8:16]) || !allZero(in[80:96]) || !allZero(in[100:272]) {
		m.resourceFailure(out, 3)
		return nil
	}
	ctx := in[16:80]
	clean := bytes.Clone(ctx)
	for _, name := range []string{"free", "umr_en", "access_mode_1_0", "lr", "lw", "rr", "rw", "qpn", "mkey_7_0", "pd", "translations_octword_size"} {
		set(clean, "mkc", name, 0)
	}
	pd := get32(ctx, "mkc", "pd")
	capacity := get(ctx, "mkc", "translations_octword_size")
	if !allZero(clean) || get(ctx, "mkc", "umr_en") != 1 || get(ctx, "mkc", "access_mode_1_0") != 2 || get(ctx, "mkc", "qpn") != 0xffffff || capacity == 0 || capacity > dma.MaxKLMEntries || !m.resources[resourceKey{0x800, pd}] || m.resourceOwners[resourceKey{0x800, pd}] != uid {
		m.resourceFailure(out, 3)
		return nil
	}
	actual := uint64(binary.BigEndian.Uint32(in[96:100]))
	if !((len(in) == 272 && actual == 0 && get(ctx, "mkc", "free") == 1) || (uint64(len(in)) == 272+capacity*16 && actual == capacity && get(ctx, "mkc", "free") == 0 && allZero(in[272:]))) {
		m.resourceFailure(out, 3)
		return nil
	}
	id, ok := m.nextMKey(false, 0)
	if !ok {
		m.resourceFailure(out, 0xf)
		return nil
	}
	m.mkeys[id] = bytes.Clone(ctx)
	m.registeredKeys[id] = &registeredKey{owner: uid, klm: make([]byte, capacity*16)}
	binary.BigEndian.PutUint32(out[8:12], id)
	return nil
}

// ownedKeyPlan validates the full access before the caller transfers any bytes.
// Indirect lists resolve through live child keys, never physical addresses.
func (m *Model) ownedKeyPlan(owner uint16, pd, key uint32, address, length uint64, write bool, depth int) ([]dma.KLM, error) {
	if depth > 4 || owner == 0 || !m.userContexts[owner] || !m.resources[resourceKey{0x800, pd}] || m.resourceOwners[resourceKey{0x800, pd}] != owner || address > ^uint64(0)-length {
		return nil, dpa.ErrPermission
	}
	ctx := m.mkeys[key>>8]
	permission := "lr"
	if write {
		permission = "lw"
	}
	if ctx == nil || get(ctx, "mkc", "free") != 0 || get32(ctx, "mkc", "pd") != pd || get(ctx, "mkc", "mkey_7_0") != uint64(key&255) || get(ctx, "mkc", permission) == 0 {
		return nil, dpa.ErrPermission
	}
	r := m.registeredKeys[key>>8]
	if r != nil && r.klm != nil {
		start, size := get(ctx, "mkc", "start_addr"), get(ctx, "mkc", "len")
		if r.owner != owner || address < start || address-start > size || length > size-(address-start) {
			return nil, dpa.ErrPermission
		}
		entries, err := dma.DecodeKLM(r.klm)
		if err != nil {
			return nil, fmt.Errorf("decode indirect key %x: %w", key, err)
		}
		spans, err := dma.ResolveKLM(entries, address-start, length)
		if err != nil {
			return nil, fmt.Errorf("resolve indirect key %x: %w", key, err)
		}
		var plan []dma.KLM
		for _, span := range spans {
			children, err := m.ownedKeyPlan(owner, pd, span.Key, span.Address, uint64(span.Length), write, depth+1)
			if err != nil {
				return nil, err
			}
			if len(plan)+len(children) > dma.MaxKLMEntries {
				return nil, dpa.ErrPermission
			}
			plan = append(plan, children...)
		}
		return plan, nil
	}
	if length > 1<<20 || !m.keyAllows(key, pd, write) {
		return nil, dpa.ErrPermission
	}
	if r == nil {
		if get(ctx, "mkc", "access_mode_1_0") != 1 || !m.keyRange(key, pd, address, length, write) {
			return nil, dpa.ErrPermission
		}
	} else {
		start, size := get(ctx, "mkc", "start_addr"), get(ctx, "mkc", "len")
		mem := m.userMemory[r.memory]
		access := uint64(1)
		if write {
			access = 2
		}
		if r.device || r.owner != owner || mem == nil || mem.owner != owner || address < start || address-start > size || length > size-(address-start) || r.offset > ^uint64(0)-(address-start) || !mem.mapping().Range(r.offset+address-start, length, access) {
			return nil, dpa.ErrPermission
		}
	}
	if length == 0 {
		return nil, nil
	}
	return []dma.KLM{{Key: key, Address: address, Length: uint32(length)}}, nil
}

func (m *Model) copyIndirectKeys(owner uint16, pd, sk uint32, sa uint64, dk uint32, da uint64, n uint32) error {
	src, err := m.ownedKeyPlan(owner, pd, sk, sa, uint64(n), false, 0)
	if err != nil {
		return err
	}
	dst, err := m.ownedKeyPlan(owner, pd, dk, da, uint64(n), true, 0)
	if err != nil {
		return err
	}
	data := make([]byte, n)
	offset := 0
	for _, span := range src {
		end := offset + int(span.Length)
		if err := m.transferOwnedRegisteredMemory(owner, span.Key, span.Address, data[offset:end], false); err != nil {
			return err
		}
		offset = end
	}
	offset = 0
	for _, span := range dst {
		end := offset + int(span.Length)
		if err := m.transferOwnedRegisteredMemory(owner, span.Key, span.Address, data[offset:end], true); err != nil {
			return err
		}
		offset = end
	}
	return nil
}

func (m *Model) validateCheckpointIndirectKeys() error {
	for id, r := range m.registeredKeys {
		if r == nil || r.klm == nil {
			continue
		}
		ctx := m.mkeys[id]
		if ctx == nil || r.device || r.memory != 0 || r.offset != 0 || r.owner == 0 || !m.userContexts[r.owner] || get(ctx, "mkc", "access_mode_1_0") != 2 || get(ctx, "mkc", "access_mode_4_2") != 0 || get(ctx, "mkc", "umr_en") != 1 || get(ctx, "mkc", "translations_octword_size") != uint64(len(r.klm)/16) || len(r.klm) == 0 || len(r.klm) > dma.MaxKLMEntries*16 || len(r.klm)%16 != 0 {
			return fmt.Errorf("invalid indirect key %d checkpoint state", id)
		}
		pd := get32(ctx, "mkc", "pd")
		if !m.resources[resourceKey{0x800, pd}] || m.resourceOwners[resourceKey{0x800, pd}] != r.owner {
			return fmt.Errorf("invalid indirect key %d protection-domain owner", id)
		}
		entries, err := dma.DecodeKLM(r.klm)
		if err != nil {
			return fmt.Errorf("invalid indirect key %d translations: %w", id, err)
		}
		if get(ctx, "mkc", "free") == 0 {
			start, length := get(ctx, "mkc", "start_addr"), get(ctx, "mkc", "len")
			if start > ^uint64(0)-length {
				return fmt.Errorf("invalid indirect key %d range", id)
			}
			if _, err := dma.ResolveKLM(entries, 0, length); err != nil {
				return fmt.Errorf("invalid indirect key %d coverage: %w", id, err)
			}
		}
	}
	return nil
}
