// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"encoding/binary"
	"fmt"

	"github.com/nvidia-dev/vmctl/devices/mlx5/ib/management"
)

// Layouts and selection semantics are pinned to Linux v7.0 mlx5_ifc.h and
// drivers/net/ethernet/mellanox/mlx5/core/vport.c. mlx5_port_immutable queries
// this context even when ib_virt=0 selects legacy MAD queries elsewhere.
const ibVPortContextSize = 512

func (m *Model) handleInfiniBandVPort(op uint16, in, out []byte) (bool, error) {
	if op < 0x762 || op > 0x765 {
		return false, nil
	}
	if len(out) < 16 {
		return true, ibFailure("InfiniBand vport response is shorter than its command header", nil)
	}
	inputSize := 16
	if op == 0x763 {
		inputSize += ibVPortContextSize
	}
	if len(in) != inputSize {
		m.rejectInfiniBand(out, 0x50, ibFailure("Invalid InfiniBand vport request length", fmt.Errorf("opcode %#x bytes %d", op, len(in))))
		return true, nil
	}
	// Linux leaves port_num=0 for single-port HCAs. Explicit port1 is also
	// accepted. Other vports, port planes, UIDs, and modifiers are unsupported.
	if !allZero(in[2:9]) || in[9] > 1 || !allZero(in[10:14]) ||
		(op == 0x762 || op == 0x763) && !allZero(in[14:16]) {
		m.rejectInfiniBand(out, 3, ibFailure("InfiniBand vport request does not select the local port", nil))
		return true, nil
	}
	if !m.initialized {
		m.resourceFailure(out, 4)
		return true, nil
	}
	switch op {
	case 0x762:
		if len(out) < 16+ibVPortContextSize {
			m.resourceFailure(out, 0x51)
			return true, nil
		}
		m.queryInfiniBandVPort(out[16:])
	case 0x763:
		ctx := in[16:]
		mask := binary.BigEndian.Uint32(ctx[68:72])
		// Board identity and the physical state remain under their persistent
		// identity store and SMA. The only mutable vport capability is IsSM.
		if !allZero(ctx[:64]) || !allZero(ctx[72:]) || mask & ^uint32(2) != 0 {
			m.rejectInfiniBand(out, 3, ibFailure("Unsupported InfiniBand vport modification", nil))
			return true, nil
		}
		if mask&2 != 0 {
			m.ib.port.SetSMEnabled(binary.BigEndian.Uint32(ctx[64:68])&2 != 0)
		}
	case 0x764, 0x765:
		index := int(binary.BigEndian.Uint16(in[14:16]))
		capacity, stride := management.GIDCapacity, 16
		if op == 0x765 {
			capacity, stride = management.PKeyCapacity, 4
		}
		start, count := index, 1
		if index == 0xffff {
			start, count = 0, capacity
		} else if index >= capacity {
			m.rejectInfiniBand(out, 3, ibFailure("InfiniBand vport table index is out of range", fmt.Errorf("opcode %#x index %d capacity %d", op, index, capacity)))
			return true, nil
		}
		if len(out) < 16+count*stride {
			m.resourceFailure(out, 0x51)
			return true, nil
		}
		clear(out[16:])
		if op == 0x764 {
			binary.BigEndian.PutUint16(out[12:14], uint16(count))
		}
		for i := range count {
			if op == 0x764 {
				gid, err := m.ib.port.GID(uint16(start + i))
				if err != nil {
					return true, err
				}
				copy(out[16+i*stride:], gid[:])
			} else {
				pkey, err := m.ib.port.PKey(uint16(start + i))
				if err != nil {
					return true, err
				}
				binary.BigEndian.PutUint16(out[18+i*stride:20+i*stride], pkey)
			}
		}
	}
	return true, nil
}

func (m *Model) queryInfiniBandVPort(ctx []byte) {
	clear(ctx)
	p := m.ib.port.Snapshot()
	info := m.ib.port.PortInfo()
	ctx[32] = 0x40                   // has_smi; no raw packets, GRH requirement, or virtualization.
	ctx[34] = p.PhysicalState<<4 | 2 // MLX5_POLICY_FOLLOW, driver.h v7.0.
	ctx[35] = p.State<<4 | p.State
	binary.BigEndian.PutUint64(ctx[40:48], p.SystemGUID)
	binary.BigEndian.PutUint64(ctx[48:56], p.PortGUID)
	binary.BigEndian.PutUint64(ctx[56:64], p.NodeGUID)
	copy(ctx[64:68], info[20:24])
	binary.BigEndian.PutUint32(ctx[68:72], 2) // Only IsSM is writable.
	binary.BigEndian.PutUint16(ctx[96:98], p.LID)
	ctx[98], ctx[99] = info[41]>>4, p.SubnetTimeout
	binary.BigEndian.PutUint16(ctx[100:102], p.SMLID)
	ctx[102] = p.SML << 4
}
