// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
)

func (m *Model) hostReceiveQPCreate(in, out []byte) error {
	return m.hostQPCreate(in, out, true)
}

func (m *Model) hostQPCreate(in, out []byte, receive bool) error {
	fail := func(status byte) error { m.resourceFailure(out, status); return nil }
	r, status := dpa.DecodeSendQPCreate(in, len(out))
	stride := uint(6)
	if receive {
		r, status = dpa.DecodeReceiveQPCreate(in, len(out))
		stride = 4
	}
	if status != 0 {
		return fail(status)
	}
	if r.SendDoorbellMode != 0 {
		return fail(2)
	}
	if r.Owner == 0 || !m.userContexts[r.Owner] {
		return fail(5)
	}
	for _, resource := range []resourceKey{{0x800, r.PD}, {0x802, r.UAR}} {
		if !m.resources[resource] || m.resourceOwners[resource] != r.Owner {
			return fail(5)
		}
	}
	cqs := []uint32{r.SendCQ}
	if receive {
		cqs = append(cqs, r.ReceiveCQ)
	} else if r.ReceiveCQ != 0 {
		// Zero-RQ queues may still name a receive CQ; validate it if supplied.
		cqs = append(cqs, r.ReceiveCQ)
	}
	for _, id := range cqs {
		cq := m.cqs[id]
		if cq == nil || cq.owner != r.Owner || cq.dumem != 0 {
			return fail(5)
		}
	}
	ring, ok := m.userRing(r.Owner, r.RingMemory, r.RingOffset, r.LogSize, stride, 1)
	db, dbOK := m.userRing(r.Owner, r.DoorbellMemory, r.DoorbellOffset, 0, 3, 1)
	if !ok || !dbOK || len(db.Pages) != 1 {
		return fail(3)
	}
	if len(m.rdmaQPs) >= int(m.resourceLimit("max_qp", 64)) || m.nextRDMAQP >= 0xffffff {
		return fail(0xf)
	}
	if m.nextRDMAQP < 0x400000 {
		m.nextRDMAQP = 0x400000
	}
	id := m.nextRDMAQP
	m.nextRDMAQP++
	qp := &rdmaQP{dpaOwner: r.Owner, dpaUAR: r.UAR, dpaSendCQ: r.SendCQ, dpaReceiveCQ: r.ReceiveCQ, dpaDoorbell: db.Pages[0] + db.BaseOffset, ring: ring, hostRingUMEM: r.RingMemory, hostDoorbellUMEM: r.DoorbellMemory, hostRingOffset: r.RingOffset, hostDoorbellOffset: r.DoorbellOffset}
	copy(qp.context[:], in[24:256])
	m.rdmaQPs[id] = qp
	binary.BigEndian.PutUint32(out[8:], id)
	return nil
}

// hostDMAQPCreate accepts an ordinary zero-RQ RC queue in the extended
// mailbox form. Migration state and timestamp selection grant no DMA access.
func (m *Model) hostDMAQPCreate(in, out []byte) error {
	if len(in) != 464 || !allZero(in[272:]) || in[26] != 0x18 || in[35]&^byte(0x40) != 0 || in[25] != 0 {
		m.resourceFailure(out, 3)
		return nil
	}
	normalized := append([]byte(nil), in[:272]...)
	normalized[26] = 0
	normalized[35] = 0
	if err := m.hostQPCreate(normalized, out, false); err != nil {
		return err
	}
	if out[0] == 0 {
		id := binary.BigEndian.Uint32(out[8:12])
		copy(m.rdmaQPs[id].context[:], in[24:256])
	}
	return nil
}
