// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import "github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"

// readDPAImage is called with the model resource lock held. The shared snapshot
// reader bounds allocation; this adapter validates live model ownership and DMA.
// It does not create a process or advertise DPA capabilities.
func (m *Model) readDPAImage(owner uint16, request dpa.Request) ([]byte, error) {
	return dpa.ReadProcessImage(owner, request, m.readOwnedRegisteredMemory)
}

func (m *Model) readOwnedRegisteredMemory(owner uint16, key uint32, address uint64, dst []byte) error {
	return m.transferOwnedRegisteredMemory(owner, key, address, dst, false)
}

func (m *Model) transferOwnedRegisteredMemory(owner uint16, key uint32, address uint64, dst []byte, write bool) error {
	ctx := m.mkeys[key>>8]
	if owner == 0 || !m.userContexts[owner] || ctx == nil {
		return dpa.ErrPermission
	}
	pd := get32(ctx, "mkc", "pd")
	if !m.resources[resourceKey{0x800, pd}] || m.resourceOwners[resourceKey{0x800, pd}] != owner || !m.keyAllows(key, pd, write) || address > ^uint64(0)-uint64(len(dst)) {
		return dpa.ErrPermission
	}
	registered := m.registeredKeys[key>>8]
	if registered == nil {
		// Kernel-created user MTTs inherit the owning PD; physical/kernel-wide
		// keys cannot be used as an arbitrary DMA escape from a user process.
		if get(ctx, "mkc", "access_mode_1_0") != 1 || len(m.mkeyPages[key>>8]) == 0 || !m.keyRange(key, pd, address, uint64(len(dst)), write) {
			return dpa.ErrPermission
		}
		ok, err := m.keyTransfer(key, pd, address, dst, write)
		if err != nil {
			return err
		}
		if !ok {
			return dpa.ErrPermission
		}
		return nil
	}
	memory := m.userMemory[registered.memory]
	if registered.owner != owner || memory == nil || memory.owner != owner {
		return dpa.ErrPermission
	}
	start, size := get(ctx, "mkc", "start_addr"), get(ctx, "mkc", "len")
	if address < start || address-start > size || uint64(len(dst)) > size-(address-start) || registered.offset > ^uint64(0)-(address-start) {
		return dpa.ErrPermission
	}
	offset := registered.offset + address - start
	access := uint64(1)
	if write {
		access = 2
	}
	if !memory.mapping().Range(offset, uint64(len(dst)), access) {
		return dpa.ErrPermission
	}
	ok, err := memory.mapping().Transfer(m.memory, offset, dst, write)
	if err != nil {
		return dmaFailure("transfer registered DPA memory", err)
	}
	if !ok {
		return dpa.ErrPermission
	}
	return nil
}
