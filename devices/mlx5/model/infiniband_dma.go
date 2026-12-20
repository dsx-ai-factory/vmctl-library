// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package model

import (
	"fmt"

	"github.com/NVIDIA/vmctl/devices/mlx5/ib/transport"
)

type infiniBandMemory struct{ model *Model }

func (d infiniBandMemory) Validate(pd, key uint32, address uint64, length uint32, access transport.Access) error {
	m := d.model
	ctx := m.mkeys[key>>8]
	if ctx == nil || !m.resources[resourceKey{0x800, pd}] || getField(ctx, mkcPd) != uint64(pd) || getField(ctx, mkcMkey70) != uint64(key&255) || getField(ctx, mkcFree) != 0 {
		return ibFailure("InfiniBand memory key is invalid or belongs to another protection domain", fmt.Errorf("PD %d key %#x address %#x length %d", pd, key, address, length))
	}
	permission, name := mkcLr, "lr"
	switch access {
	case transport.LocalRead:
	case transport.LocalWrite:
		permission, name = mkcLw, "lw"
	case transport.RemoteRead:
		permission, name = mkcRr, "rr"
	case transport.RemoteWrite:
		permission, name = mkcRw, "rw"
	case transport.RemoteAtomic:
		permission, name = mkcA, "a"
	default:
		return ibFailure("invalid InfiniBand memory access type", nil)
	}
	if getField(ctx, permission) == 0 {
		return ibFailure("InfiniBand memory permission denied", fmt.Errorf("PD %d key %#x required %s", pd, key, name))
	}
	write := access == transport.LocalWrite || access == transport.RemoteWrite || access == transport.RemoteAtomic
	if m.registeredKeys[key>>8] != nil {
		// Explicit DevX UMEM registrations are not part of this IB profile.
		return ibFailure("InfiniBand requires a kernel-managed memory registration", nil)
	}
	if !m.keyRange(key, pd, address, uint64(length), write) {
		return ibFailure("InfiniBand registered memory range is invalid", fmt.Errorf("PD %d key %#x address %#x length %d", pd, key, address, length))
	}
	return nil
}

func (d infiniBandMemory) Read(pd, key uint32, address uint64, dst []byte, remote bool) error {
	access := transport.LocalRead
	if remote {
		access = transport.RemoteRead
	}
	return d.transfer(pd, key, address, dst, access, false)
}

func (d infiniBandMemory) Write(pd, key uint32, address uint64, src []byte, remote bool) error {
	access := transport.LocalWrite
	if remote {
		access = transport.RemoteWrite
	}
	return d.transfer(pd, key, address, src, access, true)
}

func (d infiniBandMemory) transfer(pd, key uint32, address uint64, data []byte, access transport.Access, write bool) error {
	if len(data) > 1<<20 {
		return ibFailure("InfiniBand DMA transfer exceeds 1 MiB", nil)
	}
	if err := d.Validate(pd, key, address, uint32(len(data)), access); err != nil {
		return err
	}
	ok, err := d.model.keyTransfer(key, pd, address, data, write)
	if err != nil {
		return err
	}
	if !ok {
		return ibFailure("InfiniBand registered memory changed during transfer", nil)
	}
	return nil
}
