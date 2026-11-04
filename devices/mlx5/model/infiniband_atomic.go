// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"bytes"
	"encoding/binary"

	"github.com/nvidia-dev/vmctl/devices/mlx5/ib/transport"
)

// Linux v7.0 mlx5_ifc_atomic_caps_bits. Only standard eight-byte HCA atomics
// are implemented; masked/extended, PCIe and global atomicity are absent.
func infiniBandAtomicCaps() [256]byte {
	var caps [256]byte
	setField(caps[:], wireField{0x40, 2}, 1) // requestor result in host byte order
	setField(caps[:], wireField{0x46, 1}, 1)
	setField(caps[:], wireField{0x90, 16}, 3) // compare-and-swap and fetch-and-add
	setField(caps[:], wireField{0xb0, 16}, 8)
	return caps
}

func (m *Model) infiniBandAtomicCapsCommand(op uint16, in, out []byte) bool {
	if len(in) < 8 || op != 0x100 && op != 0x109 || binary.BigEndian.Uint16(in[6:8])>>1 != 3 {
		return false
	}
	if len(out) < 16 || len(in) < 16 || op == 0x109 && len(in) != 4112 || op == 0x100 && len(in) != 16 {
		m.resourceFailure(out, 0x50)
		return true
	}
	if !m.enabled || op == 0x109 && m.initialized {
		m.resourceFailure(out, 4)
		return true
	}
	if !allZero(in[2:6]) || !allZero(in[8:16]) || op == 0x109 && binary.BigEndian.Uint16(in[6:8]) != 6 {
		m.resourceFailure(out, 3)
		return true
	}
	if op == 0x100 {
		if len(out) < 4112 {
			m.resourceFailure(out, 0x51)
		} else {
			caps := infiniBandAtomicCaps()
			copy(out[16:], caps[:])
		}
		return true
	}
	// The stock driver's SET_HCA_CAP chooses host endian results using an
	// otherwise zero capability buffer. No broader capability is writable.
	expected := make([]byte, 4096)
	setField(expected, wireField{0x40, 2}, 1)
	if !bytes.Equal(in[16:], expected) {
		m.resourceFailure(out, 3)
	}
	return true
}

// Atomic runs entirely in the owning frontend callback. Both supported guest
// architectures (amd64 and arm64) use little endian host memory. All incoming
// QPs on this HCA share this serialized execution point; CPU/DMA atomicity and
// physical PCIe atomic operations are deliberately not advertised.
func (d infiniBandMemory) Atomic(pd, key uint32, address uint64, compare, swapAdd uint64, fetchAdd bool) (uint64, error) {
	if address&7 != 0 {
		return 0, ibFailure("InfiniBand atomic address must be eight-byte aligned", nil)
	}
	if err := d.Validate(pd, key, address, 8, transport.RemoteAtomic); err != nil {
		return 0, err
	}
	var data [8]byte
	ok, err := d.model.keyTransfer(key, pd, address, data[:], false)
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, ibFailure("InfiniBand atomic memory read was rejected", nil)
	}
	old := binary.LittleEndian.Uint64(data[:])
	next := swapAdd
	if fetchAdd {
		next = old + swapAdd
	} else if old != compare {
		return old, nil
	}
	binary.LittleEndian.PutUint64(data[:], next)
	ok, err = d.model.keyTransfer(key, pd, address, data[:], true)
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, ibFailure("InfiniBand atomic memory write was rejected", nil)
	}
	return old, nil
}
