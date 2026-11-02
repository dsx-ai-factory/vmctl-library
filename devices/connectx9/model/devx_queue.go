// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"bytes"
	"encoding/binary"
)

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
		} else {
			if len(in) != 16 || in[8] != 0 || !allZero(in[12:]) {
				m.resourceFailure(out, 3)
				return nil
			}
		}
		return m.nicCommand(op, in, out)
	}
	if op == 0x904 && len(in) >= 272 && in[33]&1 == 0 {
		return m.nicCommand(op, in, out)
	}
	if op >= 0x905 && op <= 0x907 && len(in) >= 16 {
		obj := m.objects[resourceKey{0x904, binary.BigEndian.Uint32(in[8:12]) & 0xffffff}]
		if obj != nil && obj.owner == uid {
			return m.nicCommand(op, in, out)
		}
	}

	m.resourceFailure(out, 3)
	return nil
}

func umemExtent(memory *userMemory, offset, size uint64) (uint64, bool) {
	return memory.mapping().Extent(offset, size)
}
