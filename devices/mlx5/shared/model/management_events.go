// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import "encoding/binary"

// Management events are coalesced hints to re-query current state, not an
// ordered history. Snapshot subscribed EQ identities so retirement/reuse cannot
// redirect pending DMA. Each EQ progresses independently under backpressure.
func (m *Model) queueManagementEvent(pending *map[byte]*eventQueue, kind byte) {
	if *pending == nil {
		*pending = make(map[byte]*eventQueue)
	}
	for id, eq := range m.eqs {
		if eq.mask[kind/64]&(uint64(1)<<(kind%64)) != 0 {
			(*pending)[id] = eq
		}
	}
	if len(*pending) != 0 && m.notifier != nil {
		m.notifier.Notify()
	}
}

func (m *Model) flushManagementEvent(pending map[byte]*eventQueue, kind byte) error {
	for id, eq := range pending {
		if m.eqs[id] != eq {
			delete(pending, id)
			continue
		}
		if eq.producer-eq.consumer >= uint32(1)<<eq.LogSize {
			continue
		}
		// Both supported notifications have zero payload: vport zero for NIC
		// changes; ESW_FUNCTIONS_CHANGED requests a fresh inventory query.
		var data [32]byte
		if kind == 0x0d {
			binary.BigEndian.PutUint16(data[2:4], m.remoteVFNumber)
		}
		if err := m.emitEvent(eq, kind, 0, data); err != nil {
			return err
		}
		delete(pending, id)
	}
	return nil
}
