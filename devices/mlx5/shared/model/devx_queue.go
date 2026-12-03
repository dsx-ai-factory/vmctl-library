// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package model

import (
	"bytes"
	"encoding/binary"
)

// devxQueueCommand implements the prerequisite transport for HWS. Userspace
// HWS uses non-wire SQs with UMEM (DPDK mlx5dr_cmd_sq_create); ibverbs CQ
// creation supplies kernel-pinned PAS with the context UID (OFED cq.c).
// NOP and the supported GTA STE subset execute; other opcodes complete as errors.
func (m *Model) devxQueueCommand(op uint16, in, out []byte) error {
	if len(out) < 16 {
		m.resourceFailure(out, 0x51)
		return nil
	}
	if !m.initialized {
		m.resourceFailure(out, 4)
		return nil
	}
	uid, owned := m.steeringOwner(in)
	if !owned || uid == 0 || !allZero(in[4:8]) {
		m.resourceFailure(out, 3)
		return nil
	}
	if op >= 0x400 && op <= 0x402 {
		if op == 0x400 {
			deviceUAR := false
			if len(in) >= 80 {
				uar, exists := m.dpaUARs[get32(in[16:80], "cqc", "uar_page")]
				deviceUAR = exists && uar.owner == uid
			}
			if len(in) == 272 && (deviceUAR || get(in[16:80], "cqc", "apu_cq") != 0 || get(in, "create_cq_in", "cq_umem_valid") != 0 && get(in, "create_cq_in", "cq_umem_id") == 0) {
				return m.dpaCQCreate(uid, in, out)
			}
			if len(in) >= 272 && get(in, "create_cq_in", "cq_umem_valid") != 0 {
				return m.nicCommand(op, in, out)
			}
			if len(in) < 280 || !allZero(in[8:16]) || !allZero(in[80:272]) {
				m.resourceFailure(out, 3)
				return nil
			}
			ctx := bytes.Clone(in[16:80])
			for _, name := range []string{"log_cq_size", "uar_page", "c_eqn_or_apu_element", "dbr_addr", "log_page_size", "cqe_sz"} {
				set(ctx, "cqc", name, 0)
			}
			uar := get32(in[16:80], "cqc", "uar_page")
			if !allZero(ctx) || !m.resources[resourceKey{0x802, uar}] || m.resourceOwners[resourceKey{0x802, uar}] != uid {
				m.resourceFailure(out, 3)
				return nil
			}
		} else if len(in) != 16 || in[8] != 0 || !allZero(in[12:]) {
			m.resourceFailure(out, 3)
			return nil
		}
		return m.nicCommand(op, in, out)
	}
	if op == 0x904 && len(in) >= 272 && in[33]&1 == 0 {
		return m.nicCommand(op, in, out)
	}
	if op >= 0x905 && op <= 0x907 && len(in) >= 16 {
		obj := m.objects[resourceKey{0x904, binary.BigEndian.Uint32(in[8:12]) & 0xffffff}]
		if obj != nil && !obj.nonWire && obj.owner == uid {
			return m.nicCommand(op, in, out)
		}
	}
	if len(in) < 16 {
		m.resourceFailure(out, 3)
		return nil
	}
	if op != 0x904 {
		size := 16
		if op == 0x905 {
			size = 272
		}
		if len(in) != size || in[8]&15 != 0 || !allZero(in[12:16]) {
			m.resourceFailure(out, 3)
			return nil
		}
		if op == 0x905 {
			ctx := bytes.Clone(in[32:])
			state := get(ctx, "sqc", "state")
			if state != 0 && state != 1 && state != 3 {
				m.resourceFailure(out, 3)
				return nil
			}
			set(ctx, "sqc", "state", 0)
			if !allZero(in[16:32]) || !allZero(ctx) {
				m.resourceFailure(out, 3)
				return nil
			}
		} else if in[8] != 0 {
			m.resourceFailure(out, 3)
			return nil
		}
		return m.nicCommand(op, in, out)
	}
	if len(in) != 272 || !allZero(in[8:32]) {
		m.resourceFailure(out, 3)
		return nil
	}
	ctx := in[32:]
	wq := ctx[48:]
	clean := bytes.Clone(ctx[:48])
	clean[0] &^= 0x10
	clean[1] &^= 1
	set(clean, "sqc", "cqn", 0)
	// Require non_wire and flush_in_error_en; no TIS, wire sends or timestamps.
	if ctx[0] != 0x10 || ctx[1] != 1 || !allZero(clean) {
		m.resourceFailure(out, 3)
		return nil
	}
	clean = bytes.Clone(wq)
	for _, name := range []string{"wq_type", "pd", "uar_page", "dbr_addr", "log_wq_stride", "log_wq_sz"} {
		set(clean, "wq", name, 0)
	}
	clear(clean[36:37])
	clear(clean[40:56])
	if !allZero(clean) || wq[36] != 0xc0 || get(wq, "wq", "wq_type") != 1 || get(wq, "wq", "log_wq_stride") != 6 {
		m.resourceFailure(out, 3)
		return nil
	}
	pd, uar, cqn := get32(wq, "wq", "pd"), get32(wq, "wq", "uar_page"), get32(ctx, "sqc", "cqn")
	cq := m.cqs[cqn]
	if !m.resources[resourceKey{0x800, pd}] || m.resourceOwners[resourceKey{0x800, pd}] != uid || !m.resources[resourceKey{0x802, uar}] || m.resourceOwners[resourceKey{0x802, uar}] != uid || cq == nil || cq.owner != uid {
		m.resourceFailure(out, 3)
		return nil
	}
	ringID, dbID := binary.BigEndian.Uint32(wq[44:48]), binary.BigEndian.Uint32(wq[40:44])
	ringMem, dbMem := m.userMemory[ringID], m.userMemory[dbID]
	LogSize := uint(get(wq, "wq", "log_wq_sz"))
	if ringMem == nil || dbMem == nil || ringMem.owner != uid || dbMem.owner != uid || uint64(LogSize) > m.resourceLog("max_wq_size", 1<<15) {
		m.resourceFailure(out, 3)
		return nil
	}
	offset := binary.BigEndian.Uint64(wq[48:56])
	size := uint64(1) << (LogSize + 6)
	// The supported cyclic ring starts on a registered page boundary. Doorbell
	// offsets may be any aligned eight-byte extent within one pinned page.
	start, ok := umemExtent(ringMem, offset, size)
	if !ok || start&((uint64(1)<<ringMem.PageShift)-1) != 0 {
		m.resourceFailure(out, 3)
		return nil
	}
	ring := dmaRing{PageShift: ringMem.PageShift, LogSize: LogSize, LogStride: 6}
	count := (size + (uint64(1) << ring.PageShift) - 1) >> ring.PageShift
	for n := uint64(0); n < count; n++ {
		page := ringMem.Pages[(start>>ring.PageShift)+n]
		if page&1 == 0 {
			m.resourceFailure(out, 3)
			return nil
		}
		ring.Pages = append(ring.Pages, page&^3)
	}
	dbStart, ok := umemExtent(dbMem, get(wq, "wq", "dbr_addr"), 8)
	if !ok || dbStart&7 != 0 || (dbStart&((uint64(1)<<dbMem.PageShift)-1))+8 > uint64(1)<<dbMem.PageShift {
		m.resourceFailure(out, 3)
		return nil
	}
	dbPage := dbMem.Pages[dbStart>>dbMem.PageShift]
	if dbPage&1 == 0 {
		m.resourceFailure(out, 3)
		return nil
	}
	doorbell := (dbPage &^ 3) + (dbStart & ((uint64(1) << dbMem.PageShift) - 1))
	for id := uint32(1); id <= m.objectLimit(0x904); id++ {
		key := resourceKey{0x904, id}
		if m.objects[key] == nil {
			m.objects[key] = &nicObject{owner: uid, context: bytes.Clone(ctx), ring: ring, nonWire: true, doorbell: doorbell, queueMemory: ringID, doorbellMemory: dbID}
			binary.BigEndian.PutUint32(out[8:12], id)
			return nil
		}
	}
	m.resourceFailure(out, 0xf)
	return nil
}

func umemExtent(memory *userMemory, offset, size uint64) (uint64, bool) {
	return memory.mapping().Extent(offset, size)
}
