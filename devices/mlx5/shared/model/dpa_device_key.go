// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
)

// deviceKeyCreate handles the public FlexIO mode-8 DUMEM registration form.
// Device keys are deliberately excluded from the generic physical DMA backend.
func (m *Model) deviceKeyCreate(uid uint16, in, out []byte) error {
	fail := func(status byte) error { m.resourceFailure(out, status); return nil }
	if !allZero(in[8:12]) || !allZero(in[13:16]) || !allZero(in[80:100]) || !allZero(in[112:]) {
		return fail(3)
	}
	ctx := in[16:80]
	clean := bytes.Clone(ctx)
	for _, name := range []string{"access_mode_4_2", "lw", "lr", "qpn", "mkey_7_0", "pd", "start_addr", "len"} {
		set(clean, "mkc", name, 0)
	}
	pd := get32(ctx, "mkc", "pd")
	if !allZero(clean) || get(ctx, "mkc", "access_mode_4_2") != 2 || get(ctx, "mkc", "qpn") != 0xffffff || !m.resources[resourceKey{0x800, pd}] || m.resourceOwners[resourceKey{0x800, pd}] != uid {
		return fail(3)
	}
	mid := binary.BigEndian.Uint32(in[100:])
	offset := binary.BigEndian.Uint64(in[104:])
	start, length := get(ctx, "mkc", "start_addr"), get(ctx, "mkc", "len")
	if length == 0 || start > ^uint64(0)-length || m.dpaProcesses == nil || m.dpaProcesses.DUMEMExtent(uid, mid, offset, length) != nil {
		return fail(3)
	}
	if id, ok := m.nextMKey(false, 0); ok {
		m.mkeys[id] = bytes.Clone(ctx)
		m.registeredKeys[id] = &registeredKey{owner: uid, memory: mid, offset: offset, device: true}
		binary.BigEndian.PutUint32(out[8:], id)
		return nil
	}
	return fail(0xf)
}

// transferDeviceKey is the device-memory counterpart to owned host-MR access.
// The caller must run outside a DPA interpreter callback (which holds its lock).
func (m *Model) transferDeviceKey(uid uint16, key, pd uint32, address uint64, data []byte, write bool) error {
	memory, offset, err := m.deviceKeyRange(uid, key, pd, address, uint64(len(data)), write)
	if err != nil {
		return err
	}
	return m.dpaProcesses.TransferDUMEM(uid, memory, offset, data, write)
}

// deviceKeyRange authenticates a complete segment without touching its data.
func (m *Model) deviceKeyRange(uid uint16, key, pd uint32, address, length uint64, write bool) (uint32, uint64, error) {
	registered := m.registeredKeys[key>>8]
	ctx := m.mkeys[key>>8]
	if uid == 0 || !m.userContexts[uid] || registered == nil || !registered.device || registered.owner != uid || ctx == nil || m.dpaProcesses == nil || !m.resources[resourceKey{0x800, pd}] || m.resourceOwners[resourceKey{0x800, pd}] != uid {
		return 0, 0, dpa.ErrPermission
	}
	permission := "lr"
	if write {
		permission = "lw"
	}
	if get(ctx, "mkc", "access_mode_4_2") != 2 || get(ctx, "mkc", "access_mode_1_0") != 0 || get32(ctx, "mkc", "pd") != pd || get(ctx, "mkc", "mkey_7_0") != uint64(key&255) || get(ctx, "mkc", permission) == 0 {
		return 0, 0, dpa.ErrPermission
	}
	start, size := get(ctx, "mkc", "start_addr"), get(ctx, "mkc", "len")
	if address < start || address-start >= size || length > size-(address-start) || registered.offset > ^uint64(0)-(address-start) {
		return 0, 0, dpa.ErrRange
	}
	offset := registered.offset + address - start
	if err := m.dpaProcesses.CheckDUMEM(uid, registered.memory, offset, length, write); err != nil {
		return 0, 0, err
	}
	return registered.memory, offset, nil
}
