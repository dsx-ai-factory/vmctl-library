// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
)

// dpaQueueMemory addresses the process heap by DUMEM-relative offsets. Queue
// work runs in the model event loop, outside the interpreter's lifecycle lock.
type dpaQueueMemory struct {
	processes *dpa.Processes
	owner     uint16
	id        uint32
}

func (d dpaQueueMemory) Read(address uint64, data []byte) error {
	return d.processes.TransferDUMEM(d.owner, d.id, address, data, false)
}
func (d dpaQueueMemory) Write(address uint64, data []byte) error {
	return d.processes.TransferDUMEM(d.owner, d.id, address, data, true)
}

// dpaCQCreate accepts uncompressed DPA rings attached to a host EQ, or
// thread CQs. Collapsed CQEs, compression and host-ring
// variants require separate implementations.
func (m *Model) dpaCQCreate(uid uint16, in, out []byte) error {
	fail := func(status byte) error { m.resourceFailure(out, status); return nil }
	if len(in) != 272 || !allZero(in[8:16]) || !allZero(in[93:]) || in[92] != 0x80 {
		return fail(3)
	}
	ctx := in[16:80]
	clean := bytes.Clone(ctx)
	for _, name := range []string{"st", "dbr_umem_valid", "apu_cq", "dbr_umem_id", "log_cq_size", "uar_page", "c_eqn_or_apu_element", "dbr_addr"} {
		set(clean, "cqc", name, 0)
	}
	clean[1] &^= 2 // Public CQC oi bit14: overwrite unread entries on overrun.
	apu := get(ctx, "cqc", "apu_cq") != 0
	state := get(ctx, "cqc", "st")
	if !allZero(clean) || get(ctx, "cqc", "dbr_umem_valid") != 1 || state != 0 && state != 9 {
		return fail(2)
	}
	mid := get32(ctx, "cqc", "dbr_umem_id")
	uarID := get32(ctx, "cqc", "uar_page")
	threadID := get32(ctx, "cqc", "c_eqn_or_apu_element")
	if m.dpaProcesses == nil {
		return fail(5)
	}
	var process dpa.Handle
	deviceUAR := uint32(0)
	uar, hasDPAUAR := m.dpaUARs[uarID]
	if apu {
		thread, exists := m.dpaThreads[threadID]
		if !exists || thread.owner != uid {
			return fail(5)
		}
		process = thread.process
		if hasDPAUAR && uar.owner == uid && uar.process == process {
			deviceUAR = uarID
		} else if !m.resources[resourceKey{0x802, uarID}] || m.resourceOwners[resourceKey{0x802, uarID}] != uid {
			return fail(5)
		}
	} else {
		if !hasDPAUAR || uar.owner != uid || threadID > 255 || m.eqs[byte(threadID)] == nil {
			return fail(5)
		}
		process, deviceUAR = uar.process, uarID
		threadID = 0
	}
	expected, _, _, err := m.dpaProcesses.DUMEM(uid, process)
	ringMemory := binary.BigEndian.Uint32(in[88:])
	if err != nil || mid != expected || ringMemory != 0 && ringMemory != expected {
		return fail(5)
	}
	logSize := uint(get(ctx, "cqc", "log_cq_size"))
	offset := binary.BigEndian.Uint64(in[80:])
	db := get(ctx, "cqc", "dbr_addr")
	if uint64(logSize) > m.resourceLog("max_cq_size", 1<<15) || offset&63 != 0 || db&7 != 0 {
		return fail(3)
	}
	size := uint64(64) << logSize
	if m.dpaProcesses.DUMEMExtent(uid, mid, offset, size) != nil || m.dpaProcesses.DUMEMExtent(uid, mid, db, 8) != nil {
		return fail(3)
	}
	ring := dmaRing{PageShift: 12, LogSize: logSize, LogStride: 6, BaseOffset: offset & 4095}
	count := (ring.BaseOffset + size + 4095) >> 12
	for n := uint64(0); n < count; n++ {
		ring.Pages = append(ring.Pages, (offset&^4095)+n*4096)
	}
	if id := m.allocateNICID(0x400); id != 0 {
		cq := &completionQueue{owner: uid, ring: ring, doorbell: db, dumem: mid, dpaThread: threadID, dpaUAR: deviceUAR, armed: state == 9}
		copy(cq.context[:], ctx)
		m.cqs[id] = cq
		binary.BigEndian.PutUint32(out[8:], id)
		return nil
	}
	return fail(0xf)
}
