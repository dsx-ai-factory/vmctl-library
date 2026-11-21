// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
)

func (m *Model) hostEndpointQPCreate(in, out []byte) error {
	fail := func(s byte) error { m.resourceFailure(out, s); return nil }
	r, status := dpa.DecodeEndpointQPCreate(in, len(out))
	if status != 0 {
		return fail(status)
	}
	if r.Owner == 0 || !m.userContexts[r.Owner] {
		return fail(5)
	}
	for _, key := range []resourceKey{{0x800, r.PD}, {0x802, r.UAR}} {
		if !m.resources[key] || m.resourceOwners[key] != r.Owner {
			return fail(5)
		}
	}
	_, ok := m.userRing(r.Owner, r.Memory, r.Offset, 0, 3, 1)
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
	q := &rdmaQP{dpaOwner: r.Owner, dpaUAR: r.UAR, hostRingUMEM: r.Memory, hostDoorbellUMEM: r.DoorbellMemory, hostRingOffset: r.Offset, hostDoorbellOffset: r.DoorbellOffset, dpaDoorbell: db.Pages[0] + db.BaseOffset, hostEndpoint: true}
	copy(q.context[:], in[24:256])
	m.rdmaQPs[id] = q
	binary.BigEndian.PutUint32(out[8:], id)
	return nil
}
