// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dma"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
)

func (m *Model) userUMRQPCreate(in, out []byte) error {
	normalized := bytes.Clone(in)
	if len(in) != 272 || in[25] != 12 {
		m.resourceFailure(out, 3)
		return nil
	}
	normalized[25] = 0
	r, status := dpa.DecodeSendQPCreate(normalized, len(out))
	if status != 0 {
		m.resourceFailure(out, status)
		return nil
	}
	if r.SendDoorbellMode != 0 {
		m.resourceFailure(out, 2)
		return nil
	}
	for _, res := range []resourceKey{{0x800, r.PD}, {0x802, r.UAR}} {
		if !m.resources[res] || m.resourceOwners[res] != r.Owner {
			m.resourceFailure(out, 5)
			return nil
		}
	}
	for _, id := range []uint32{r.SendCQ, r.ReceiveCQ} {
		if id == 0 {
			continue
		}
		if cq := m.cqs[id]; cq == nil || cq.owner != r.Owner {
			m.resourceFailure(out, 5)
			return nil
		}
	}
	if m.cqs[r.SendCQ] == nil {
		m.resourceFailure(out, 5)
		return nil
	}
	ring, ok := m.userRing(r.Owner, r.RingMemory, r.RingOffset, r.LogSize, 6, 1)
	db, dbOK := m.userRing(r.Owner, r.DoorbellMemory, r.DoorbellOffset, 0, 3, 1)
	if !ok || !dbOK || len(db.Pages) != 1 {
		m.resourceFailure(out, 3)
		return nil
	}
	ctx := make([]byte, 240)
	set(ctx, "sqc", "cqn", uint64(r.SendCQ))
	set(ctx[48:], "wq", "pd", uint64(r.PD))
	set(ctx[48:], "wq", "uar_page", uint64(r.UAR))
	for id := kernelUMRQPBase; id < kernelUMRQPBase+64; id++ {
		key := resourceKey{0x500, id}
		if m.objects[key] == nil {
			m.objects[key] = &nicObject{registrationOnly: true, owner: r.Owner, context: ctx, ring: ring, doorbell: db.Pages[0] + db.BaseOffset, reservedPD: r.PD, reservedCQ: r.SendCQ, reservedReceiveCQ: r.ReceiveCQ, umem: r.RingMemory, doorbellUMEM: r.DoorbellMemory}
			binary.BigEndian.PutUint32(out[8:], id)
			return nil
		}
	}
	m.resourceFailure(out, 0xf)
	return nil
}

func (m *Model) applyIndirectUMR(sq *nicObject, w []byte) (bool, error) {
	if len(w) < 128 || sq.owner == 0 || !m.userContexts[sq.owner] {
		return false, nil
	}
	key := binary.BigEndian.Uint32(w[12:16])
	id := key >> 8
	r, old := m.registeredKeys[id], m.mkeys[id]
	pd := get32(sq.context[48:], "wq", "pd")
	if r == nil || r.klm == nil || r.owner != sq.owner || old == nil || get32(old, "mkc", "pd") != pd || get(old, "mkc", "mkey_7_0") != uint64(key&255) || get(old, "mkc", "umr_en") != 1 {
		return false, nil
	}
	flags := w[16]
	if flags&15 != 0 || flags&0x60 == 0x60 || flags&0x20 != 0 && get(old, "mkc", "free") == 0 || flags&0x40 != 0 && get(old, "mkc", "free") != 0 {
		return false, nil
	}
	mask := binary.BigEndian.Uint64(w[24:32])
	ctx := bytes.Clone(old)
	for bit, name := range map[uint]string{0: "len", 6: "start_addr", 13: "mkey_7_0", 14: "qpn", 17: "lr", 18: "lw", 19: "rr", 20: "rw", 29: "free"} {
		if mask&(uint64(1)<<bit) != 0 {
			set(ctx, "mkc", name, get(w[64:128], "mkc", name))
			mask &^= uint64(1) << bit
		}
	}
	if mask != 0 || get(ctx, "mkc", "qpn") != 0xffffff || !ownedRemotePermissions(ctx) {
		return false, nil
	}
	count := uint64(binary.BigEndian.Uint16(w[20:22]))
	offset := uint64(0)
	if flags&0x10 != 0 {
		offset = uint64(binary.BigEndian.Uint32(w[32:36]))<<16 | uint64(binary.BigEndian.Uint16(w[22:24]))
	}
	capacity := uint64(len(r.klm) / 16)
	if offset > capacity || count > capacity-offset {
		return false, nil
	}
	next := bytes.Clone(r.klm)
	if count != 0 {
		var data []byte
		if flags&0x80 != 0 {
			if uint64(len(w)) < 128+count*16 {
				return false, nil
			}
			data = w[128 : 128+count*16]
		} else {
			if len(w) != 144 || uint64(binary.BigEndian.Uint32(w[128:132])) < count*16 {
				return false, nil
			}
			data = make([]byte, count*16)
			if err := m.readOwnedRegisteredMemory(sq.owner, binary.BigEndian.Uint32(w[132:136]), binary.BigEndian.Uint64(w[136:144]), data); err != nil {
				return false, fmt.Errorf("%w: read UMR translations: %w", dpa.ErrPermission, err)
			}
		}
		copy(next[offset*16:], data)
	}
	entries, err := dma.DecodeKLM(next)
	if err != nil {
		return false, nil
	}
	if get(ctx, "mkc", "free") == 0 {
		start, length := get(ctx, "mkc", "start_addr"), get(ctx, "mkc", "len")
		if length == 0 || start > ^uint64(0)-length {
			return false, nil
		}
		if _, err := dma.ResolveKLM(entries, 0, length); err != nil {
			return false, nil
		}
	}
	m.mkeys[id] = ctx
	r.klm = next
	return true, nil
}
