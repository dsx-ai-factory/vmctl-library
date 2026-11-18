// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dma"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/queue"
)

func (m *Model) submitHostLocalSend(owner uint16, id uint32, producer uint16) error {
	q := m.rdmaQPs[id]
	if owner == 0 || !m.userContexts[owner] || q == nil || q.retired || q.dpaOwner != owner || q.state != 3 || q.hostRingUMEM == 0 || q.localRQ == nil {
		return queue.ErrSend
	}
	peerID := q.localPeer
	peer := m.rdmaQPs[peerID]
	if peer == nil || peer.retired || peer.dpaOwner != owner || peer.dpaDUMEM == 0 || peer.localRQ == nil || peer.state < 2 || peer.state > 3 || peer.localPeer != id {
		return queue.ErrReceive
	}
	offset := q.hostRingOffset + (uint64(16) << q.localRQ.LogSize)
	ring, ok := m.userRing(owner, q.hostRingUMEM, offset, q.ring.LogSize, 6, 1)
	if !ok {
		return dpa.ErrPermission
	}
	if q.localSend == nil {
		q.localSend = m.newHostSendQueue(owner, id, q, peerID)
	}
	q.localSend.Ring = ring
	return q.localSend.Submit(m.memory, id, producer)
}

func (m *Model) pumpHostLocalSend(id uint32, q *rdmaQP) error {
	db, ok := m.userRing(q.dpaOwner, q.hostDoorbellUMEM, q.hostDoorbellOffset, 0, 3, 1)
	if !ok {
		return dpa.ErrPermission
	}
	var producer [4]byte
	if err := db.Transfer(m.memory, 4, producer[:], false); err != nil {
		return err
	}
	return m.submitHostLocalSend(q.dpaOwner, id, uint16(binary.BigEndian.Uint32(producer[:])))
}

func (m *Model) newHostSendQueue(owner uint16, id uint32, q *rdmaQP, peerID uint32) *queue.SendQueue {
	return &queue.SendQueue{QPN: id, PD: uint32(qpGet(q.context[:], 0x28, 24)),
		ReadKey: func(_ dma.Memory, key, pd uint32, address uint64, data []byte) error {
			if !m.keyAllows(key, pd, false) {
				return dpa.ErrPermission
			}
			return m.readOwnedRegisteredMemory(owner, key, address, data)
		},
		Deliver: func(payload []byte) error { return m.deliverLocalReceive(owner, peerID, id, payload) },
		Complete: func(counter uint16, opcode byte) error {
			return m.completeLocalQP(q.dpaSendCQ, id, counter, 0, opcode, false)
		},
	}
}
