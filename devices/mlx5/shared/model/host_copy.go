// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/queue"
)

func (m *Model) pumpHostCopy(id uint32, q *rdmaQP) error {
	if q.retired || q.state != 3 || q.hostRingUMEM == 0 || q.dpaDUMEM != 0 || q.localPeer != id || q.context[172] != 3 {
		return dpa.ErrPermission
	}
	db, ok := m.userRing(q.dpaOwner, q.hostDoorbellUMEM, q.hostDoorbellOffset, 0, 3, 1)
	ring, ringOK := m.userRing(q.dpaOwner, q.hostRingUMEM, q.hostRingOffset, q.ring.LogSize, 6, 1)
	if !ok || !ringOK {
		return dpa.ErrPermission
	}
	var producer [4]byte
	if err := db.Transfer(m.memory, 4, producer[:], false); err != nil {
		return err
	}
	if q.localCopy == nil {
		q.localCopy = m.newHostCopyQueue(id, q, ring)
	}
	return q.localCopy.Submit(m.memory, uint16(binary.BigEndian.Uint32(producer[:])))
}

func (m *Model) copyOwnedKeys(owner uint16, pd, sk uint32, sa uint64, dk uint32, da uint64, n uint32) error {
	if owner == 0 || !m.userContexts[owner] || n == 0 || n > 1<<20 {
		return dpa.ErrPermission
	}
	sourceDevice := m.registeredKeys[sk>>8] != nil && m.registeredKeys[sk>>8].device
	destinationDevice := m.registeredKeys[dk>>8] != nil && m.registeredKeys[dk>>8].device
	if destinationDevice {
		if _, _, err := m.deviceKeyRange(owner, dk, pd, da, uint64(n), true); err != nil {
			return err
		}
	} else if !m.receiveKeyRange(owner, dk, pd, da, uint64(n)) {
		return dpa.ErrPermission
	}
	data := make([]byte, n)
	if sourceDevice {
		if err := m.transferDeviceKey(owner, sk, pd, sa, data, false); err != nil {
			return err
		}
	} else {
		if !m.keyAllows(sk, pd, false) {
			return dpa.ErrPermission
		}
		if err := m.readOwnedRegisteredMemory(owner, sk, sa, data); err != nil {
			return err
		}
	}
	if destinationDevice {
		return m.transferDeviceKey(owner, dk, pd, da, data, true)
	}
	ok, err := m.receiveKeyWrite(owner, dk, pd, da, data)
	if err != nil {
		return err
	}
	if !ok {
		return dpa.ErrPermission
	}
	return nil
}

func (m *Model) newHostCopyQueue(id uint32, q *rdmaQP, ring dmaRing) *queue.CopyQueue {
	return &queue.CopyQueue{QPN: id, PD: uint32(qpGet(q.context[:], 0x28, 24)), Ring: ring,
		Copy: func(sk uint32, sa uint64, dk uint32, da uint64, n uint32) error {
			return m.copyOwnedKeys(q.dpaOwner, uint32(qpGet(q.context[:], 0x28, 24)), sk, sa, dk, da, n)
		},
		Complete: func(counter uint16, opcode byte) error {
			return m.completeLocalQP(q.dpaSendCQ, id, counter, 0, opcode, false)
		},
	}
}
