// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"encoding/binary"

	"github.com/nvidia-dev/vmctl/shared/mlx5/queue"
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
	if cq == nil || get(cq.context[:], "cqc", "uar_page") != uint64(uar) {
		return nil
	}
	ci := binary.BigEndian.Uint32(doorbell[:]) & 0xffffff
	if cq.pending(ci) > uint32(1)<<cq.ring.LogSize {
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
	return nil
}

func (m *Model) cqAvailable(id uint32) (bool, error) {
	cq := m.cqs[id]
	if cq == nil {
		return false, nil
	}
	db := m.packetDMA.completionConsumer[:]
	if err := m.memory.Read(cq.doorbell, db); err != nil {
		return false, dmaFailure("read completion consumer", err)
	}
	ci := binary.BigEndian.Uint32(db[:]) & 0xffffff
	return cq.pending(ci) < uint32(1)<<cq.ring.LogSize, nil
}

func (m *Model) completePacket(id uint32, event [64]byte) error {
	cq := m.cqs[id]
	m.packetDMA.completion = event
	if err := queue.Publish(m.memory, cq.ring, cq.producer, m.packetDMA.completion[:]); err != nil {
		return dmaFailure("publish completion", err)
	}
	cq.producer++
	return m.notifyCQ(id, cq)
}

func (cq *completionQueue) pending(consumer uint32) uint32 {
	return queue.Pending(cq.producer, consumer)
}
