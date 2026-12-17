// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"fmt"

	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
)

func crossingKey(ctx []byte) bool {
	return len(ctx) == 64 && get(ctx, "mkc", "access_mode_1_0") == 2 && get(ctx, "mkc", "access_mode_4_2") == 1
}

// Only the manager PF can create a read-only alias to its paired host key.
// The context keeps the complete target key and VHCA ID, not a host pointer.
func (m *Model) crossingKeyContext(owner uint16, ctx []byte) error {
	if !crossingKey(ctx) || !m.introspectionRole() || owner == 0 || !m.userContexts[owner] {
		return dpa.ErrPermission
	}
	clean := bytes.Clone(ctx)
	for _, name := range []string{"access_mode_1_0", "access_mode_4_2", "lr", "lw", "rr", "rw", "qpn", "mkey_7_0", "pd", "start_addr", "len", "length64", "crossing_target_vhca_id", "translations_octword_size"} {
		set(clean, "mkc", name, 0)
	}
	pd := get32(ctx, "mkc", "pd")
	start, length := get(ctx, "mkc", "start_addr"), get(ctx, "mkc", "len")
	full := get(ctx, "mkc", "length64") == 1
	if !allZero(clean) || get(ctx, "mkc", "lr") != 1 || get(ctx, "mkc", "qpn") != 0xffffff || get(ctx, "mkc", "crossing_target_vhca_id") != 1+2*uint64(m.plane) || get32(ctx, "mkc", "translations_octword_size") != m.introspectionKey() || !m.resources[resourceKey{0x800, pd}] || m.resourceOwners[resourceKey{0x800, pd}] != owner || (full && (start != 0 || length != 0)) || (!full && (length == 0 || start > ^uint64(0)-length)) {
		return dpa.ErrPermission
	}
	return nil
}

func (m *Model) crossingKeyCreate(owner uint16, in, out []byte) error {
	ctx := in[16:80]
	if len(in) != 272 || (!allZero(in[8:12]) || (in[12] != 0 && in[12] != 0x40) || !allZero(in[13:16])) || !allZero(in[80:]) || !m.introspectionAvailable() {
		m.resourceFailure(out, 3)
		return nil
	}
	if err := m.crossingKeyContext(owner, ctx); err != nil {
		m.resourceFailure(out, 3)
		return nil
	}
	id, ok := m.nextMKey(false, 0)
	if !ok {
		m.resourceFailure(out, 0xf)
		return nil
	}
	m.mkeys[id] = bytes.Clone(ctx)
	m.registeredKeys[id] = &registeredKey{owner: owner}
	binary.BigEndian.PutUint32(out[8:], id)
	return nil
}

func (m *Model) readCrossingInto(owner uint16, pd, key uint32, address uint64, destination uint32, destAddress uint64, n uint32) error {
	ctx, r := m.mkeys[key>>8], m.registeredKeys[key>>8]
	if r == nil || r.owner != owner || r.device || r.memory != 0 || r.offset != 0 || r.klm != nil || !m.introspectionAvailable() || get32(ctx, "mkc", "pd") != pd || get(ctx, "mkc", "mkey_7_0") != uint64(key&255) {
		return dpa.ErrPermission
	}
	if err := m.crossingKeyContext(owner, ctx); err != nil {
		return err
	}
	start, length := get(ctx, "mkc", "start_addr"), get(ctx, "mkc", "len")
	if address > ^uint64(0)-uint64(n) || address < start || (get(ctx, "mkc", "length64") == 0 && (address-start > length || uint64(n) > length-(address-start))) {
		return dpa.ErrPermission
	}
	return m.readIntrospectionInto(owner, pd, destination, destAddress, address, n)
}

func (m *Model) validateCheckpointCrossingKeys() error {
	for id, ctx := range m.mkeys {
		if !crossingKey(ctx) {
			continue
		}
		r := m.registeredKeys[id]
		if r == nil || r.device || r.memory != 0 || r.offset != 0 || r.klm != nil {
			return fmt.Errorf("invalid crossing key %d checkpoint registration", id)
		}
		if err := m.crossingKeyContext(r.owner, ctx); err != nil {
			return fmt.Errorf("invalid crossing key %d checkpoint context: %w", id, err)
		}
	}
	return nil
}
