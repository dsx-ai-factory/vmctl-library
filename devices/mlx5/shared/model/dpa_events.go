// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
)

type dpaProcessEvent struct {
	process dpa.Handle
	queues  map[byte]*eventQueue
}

// An object-change notification names a real process whose exit/fault status
// is queryable. EQ snapshots prevent a recycled queue receiving stale events.
func (m *Model) queueDPAProcessEvent(process dpa.Handle) {
	for id, handle := range m.dpaProcessIDs {
		if handle != process {
			continue
		}
		if m.dpaProcessEvents == nil {
			m.dpaProcessEvents = make(map[uint32]*dpaProcessEvent)
		}
		if m.dpaProcessEvents[id] != nil {
			return
		}
		event := &dpaProcessEvent{process: process, queues: make(map[byte]*eventQueue)}
		m.queueManagementEvent(&event.queues, 0x27)
		if len(event.queues) != 0 {
			m.dpaProcessEvents[id] = event
		}
		return
	}
}
func (m *Model) flushDPAProcessEvents() error {
	for id, event := range m.dpaProcessEvents {
		if m.dpaProcessIDs[id] != event.process {
			delete(m.dpaProcessEvents, id)
			continue
		}
		for eqID, eq := range event.queues {
			if m.eqs[eqID] != eq {
				delete(event.queues, eqID)
				continue
			}
			if eq.producer-eq.consumer >= uint32(1)<<eq.LogSize {
				continue
			}
			var data [32]byte
			binary.BigEndian.PutUint16(data[2:], dpa.ProcessObject)
			binary.BigEndian.PutUint32(data[4:], id)
			if err := m.emitEvent(eq, 0x27, 0, data); err != nil {
				return err
			}
			delete(event.queues, eqID)
		}
		if len(event.queues) == 0 {
			delete(m.dpaProcessEvents, id)
		}
	}
	return nil
}
