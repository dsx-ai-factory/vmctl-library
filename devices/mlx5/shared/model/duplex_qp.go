// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
)

func (m *Model) duplexQPCreate(in, out []byte) error {
	fail := func(status byte) error { m.resourceFailure(out, status); return nil }
	r, status := dpa.DecodeDuplexQPCreate(in, len(out))
	if status != 0 {
		return fail(status)
	}
	layout, err := r.Layout()
	if err != nil || layout.SendOffset&63 != 0 {
		return fail(3)
	}
	cq := m.cqs[r.ReceiveCQ]
	if cq == nil || cq.owner != r.Owner {
		return fail(5)
	}
	normalized := append([]byte(nil), in...)
	var receiveRing, sendRing dmaRing
	if cq.dumem != 0 {
		uar, ok := m.dpaUARs[r.UAR]
		if !ok || uar.owner != r.Owner || m.dpaProcesses == nil {
			return fail(5)
		}
		mid, _, _, err := m.dpaProcesses.DUMEM(r.Owner, uar.process)
		if err != nil || mid != r.RingMemory || mid != r.DoorbellMemory || mid != cq.dumem {
			return fail(5)
		}
		if m.dpaProcesses.DUMEMExtent(r.Owner, mid, layout.ReceiveOffset, layout.TotalBytes) != nil {
			return fail(3)
		}
		receiveRing = dmaRing{PageShift: 12, BaseOffset: layout.ReceiveOffset & 4095, LogSize: r.LogReceiveSize, LogStride: 4}
		for n := uint64(0); n < (receiveRing.BaseOffset+layout.ReceiveBytes+4095)>>12; n++ {
			receiveRing.Pages = append(receiveRing.Pages, (layout.ReceiveOffset&^4095)+n*4096)
		}
		normalized[33] &^= 0x78
		normalized[196] = 3
		binary.BigEndian.PutUint64(normalized[256:], layout.SendOffset)
		if err := m.dpaSendQPCreate(normalized, out); err != nil {
			return err
		}
	} else {
		var ok bool
		sendRing, ok = m.userRing(r.Owner, r.RingMemory, layout.SendOffset, r.LogSize, 6, 1)
		if !ok {
			return fail(3)
		}
		receiveRing, ok = m.userRing(r.Owner, r.RingMemory, layout.ReceiveOffset, r.LogReceiveSize, 4, 1)
		if !ok {
			return fail(3)
		}
		normalized[34] = 0x80 // Host receive creation validates resources and DBR.
		if err := m.hostReceiveQPCreate(normalized, out); err != nil {
			return err
		}
	}
	if out[0] != 0 {
		return nil
	}
	q := m.rdmaQPs[binary.BigEndian.Uint32(out[8:])]
	q.localRQ = &receiveRing
	if cq.dumem == 0 {
		q.ring = sendRing
	}
	copy(q.context[:], in[24:256])
	return nil
}
