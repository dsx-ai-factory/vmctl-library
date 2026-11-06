// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"encoding/binary"

	"github.com/nvidia-dev/vmctl/devices/mlx5/shared/dma"
	"github.com/nvidia-dev/vmctl/devices/mlx5/shared/queue"
)

type packetDMAScratch struct {
	event              [64]byte
	receiveProducer    [4]byte
	completionConsumer [4]byte
	receiveWQE         [256]byte
	completion         [64]byte
}

func (m *Model) armCQ(uar uint32, doorbell [8]byte) error {
	id := binary.BigEndian.Uint32(doorbell[4:]) & 0xffffff
	cq := m.cqs[id]
	if cq == nil || cq.dpaUAR != 0 || get(cq.context[:], "cqc", "uar_page") != uint64(uar) {
		return nil
	}
	if cq.dumem != 0 && (cq.owner == 0 || !m.userContexts[cq.owner] || !m.resources[resourceKey{0x802, uar}] || m.resourceOwners[resourceKey{0x802, uar}] != cq.owner) {
		return nil
	}
	ci := binary.BigEndian.Uint32(doorbell[:]) & 0xffffff
	if !cq.ignoreOverrun() && cq.pending(ci) > uint32(1)<<cq.ring.LogSize {
		return nil
	}
	cq.armConsumer = ci
	cq.armed = true
	m.resumeCompletion(id)
	return m.notifyCQ(id, cq)
}

func (m *Model) notifyCQ(id uint32, cq *completionQueue) error {
	if !cq.armed || cq.pending(cq.armConsumer) == 0 {
		return nil
	}
	if cq.dumem != 0 && cq.dpaThread != 0 {
		if err := m.notifyDPAThread(cq.owner, cq.dpaThread); err != nil {
			return err
		}
		cq.armed = false
		cq.pendingNotification = false
		return nil
	}
	eq := m.eqs[byte(get32(cq.context[:], "cqc", "c_eqn_or_apu_element")&0xff)]
	if eq == nil {
		return nil
	}
	var data [32]byte
	binary.BigEndian.PutUint32(data[24:28], id)
	if err := m.emitEvent(eq, 0, 0, data); err != nil {
		return err
	}
	cq.armed = false
	cq.pendingNotification = false
	return nil
}

func (m *Model) cqAvailable(id uint32) (bool, error) {
	cq := m.cqs[id]
	if cq == nil {
		return false, nil
	}
	db := m.packetDMA.completionConsumer[:]
	if err := m.cqMemory(cq).Read(cq.doorbell, db); err != nil {
		return false, dmaFailure("read completion consumer", err)
	}
	ci := binary.BigEndian.Uint32(db[:]) & 0xffffff
	return cq.ignoreOverrun() || cq.pending(ci) < uint32(1)<<cq.ring.LogSize, nil
}

func (m *Model) completePacket(id uint32, event [64]byte) error {
	cq := m.cqs[id]
	m.packetDMA.completion = event
	if err := queue.Publish(m.cqMemory(cq), cq.ring, cq.producer, m.packetDMA.completion[:]); err != nil {
		return dmaFailure("publish completion", err)
	}
	cq.producer++
	err := m.notifyCQ(id, cq)
	if cq.dumem != 0 && err != nil {
		// CQ ownership has already been published. Retain the armed state
		// for EQ-credit retry; never ask a SEND producer to republish its CQE.
		m.tracePacketDrop(err)
		return nil
	}
	return err
}

func (cq *completionQueue) ignoreOverrun() bool {
	return cq.dumem != 0 && cq.context[1]&2 != 0
}

func (cq *completionQueue) pending(consumer uint32) uint32 {
	return queue.Pending(cq.producer, consumer)
}

func (m *Model) cqMemory(cq *completionQueue) dma.Memory {
	if cq.dumem != 0 {
		return dpaQueueMemory{m.dpaProcesses, cq.owner, cq.dumem}
	}
	return m.memory
}
