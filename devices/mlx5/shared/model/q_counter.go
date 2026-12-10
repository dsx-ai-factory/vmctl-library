// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package model

import "encoding/binary"

const qCounterLimit = 64

const qCounterQueryOutSize = 256

const qCounterOutOfBufferOffset = 0x30

func (m *Model) countOutOfBuffer(rq *nicObject) {
	id := uint32(get(rq.context, "rqc", "counter_set_id"))
	if id == 0 || !m.qCounters[id] {
		return
	}
	m.qCounterOutOfBuffer[id]++
}

func (m *Model) qCounterCommand(op uint16, in, out []byte) error {
	if len(in) < 16 {
		m.resourceFailure(out, 0x50)
		return nil
	}
	if len(out) < 16 {
		m.resourceFailure(out, 0x51)
		return nil
	}
	if !m.initialized {
		m.resourceFailure(out, 4)
		return nil
	}
	if binary.BigEndian.Uint16(in[6:8]) != 0 {
		m.resourceFailure(out, 3)
		return nil
	}
	switch op {
	case opAllocQCounter:
		if len(in) != 16 || !allZero(in[8:16]) {
			m.resourceFailure(out, 3)
			return nil
		}
		for id := uint32(1); id <= m.resourceLimit("max_q_counters", qCounterLimit); id++ {
			if !m.qCounters[id] {
				m.qCounters[id] = true
				out[11] = byte(id)
				return nil
			}
		}
		m.resourceFailure(out, 0xf)
		return nil
	case opDeallocQCounter:
		if len(in) != 16 || !allZero(in[8:11]) || !allZero(in[12:16]) {
			m.resourceFailure(out, 3)
			return nil
		}
		id := uint32(in[11])
		if !m.qCounters[id] {
			m.resourceFailure(out, 5)
			return nil
		}
		delete(m.qCounters, id)
		delete(m.qCounterOutOfBuffer, id)
		return nil
	case opQueryQCounter:
		if len(in) != 32 || !allZero(in[8:24]) || in[24]&0x7f != 0 || !allZero(in[25:31]) {
			m.resourceFailure(out, 3)
			return nil
		}
		if len(out) < qCounterQueryOutSize {
			m.resourceFailure(out, 0x51)
			return nil
		}
		id := uint32(in[31])
		if !m.qCounters[id] {
			m.resourceFailure(out, 5)
			return nil
		}
		// #nosec G115 -- query_q_counter_out's out_of_buffer wire field is
		// defined as 32 bits (mlx5_ifc.h); real hardware counters of this
		// width wrap the same way on overflow, so truncating here matches
		// hardware semantics rather than losing information unexpectedly.
		binary.BigEndian.PutUint32(out[qCounterOutOfBufferOffset:qCounterOutOfBufferOffset+4], uint32(m.qCounterOutOfBuffer[id]))
		if in[24]&0x80 != 0 {
			delete(m.qCounterOutOfBuffer, id)
		}
		return nil
	}
	return nil
}
