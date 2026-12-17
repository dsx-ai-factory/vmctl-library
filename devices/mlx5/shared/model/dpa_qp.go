// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
)

func (m *Model) dpaSendQPCreate(in, out []byte) error {
	fail := func(status byte) error { m.resourceFailure(out, status); return nil }
	r, status := dpa.DecodeSendQPCreate(in, len(out))
	if status != 0 {
		return fail(status)
	}
	if r.Owner == 0 || !m.userContexts[r.Owner] || !m.resources[resourceKey{0x800, r.PD}] || m.resourceOwners[resourceKey{0x800, r.PD}] != r.Owner {
		return fail(5)
	}
	uar, ok := m.dpaUARs[r.UAR]
	if !ok || uar.owner != r.Owner || m.dpaProcesses == nil {
		return fail(5)
	}
	mid, _, _, err := m.dpaProcesses.DUMEM(r.Owner, uar.process)
	if err != nil || mid != r.RingMemory || r.DoorbellMemory != 0 && mid != r.DoorbellMemory {
		return fail(5)
	}
	cqs := []uint32{r.SendCQ}
	if r.ReceiveCQ != 0 {
		cqs = append(cqs, r.ReceiveCQ)
	}
	for _, id := range cqs {
		cq := m.cqs[id]
		if cq == nil || cq.owner != r.Owner || cq.dumem != mid {
			return fail(5)
		}
	}
	size := uint64(64) << r.LogSize
	if m.dpaProcesses.DUMEMExtent(r.Owner, mid, r.RingOffset, size) != nil || r.DoorbellMemory != 0 && m.dpaProcesses.DUMEMExtent(r.Owner, mid, r.DoorbellOffset, 8) != nil {
		return fail(3)
	}
	ring := dmaRing{PageShift: 12, LogSize: r.LogSize, LogStride: 6, BaseOffset: r.RingOffset & 4095}
	for n := uint64(0); n < (ring.BaseOffset+size+4095)>>12; n++ {
		ring.Pages = append(ring.Pages, (r.RingOffset&^4095)+n*4096)
	}
	if len(m.rdmaQPs) >= int(m.resourceLimit("max_qp", 64)) || m.nextRDMAQP >= 0xffffff {
		return fail(0xf)
	}
	if m.nextRDMAQP < 0x400000 {
		m.nextRDMAQP = 0x400000
	}
	id := m.nextRDMAQP
	m.nextRDMAQP++
	qp := &rdmaQP{dpaOwner: r.Owner, dpaDUMEM: mid, dpaUAR: r.UAR, dpaSendCQ: r.SendCQ, dpaReceiveCQ: r.ReceiveCQ, dpaDoorbell: r.DoorbellOffset, ring: ring}
	copy(qp.context[:], in[24:256])
	m.rdmaQPs[id] = qp
	binary.BigEndian.PutUint32(out[8:], id)
	return nil
}
