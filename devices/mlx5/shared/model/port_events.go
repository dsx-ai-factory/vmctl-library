// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

// Bounded state per subscribed EQ: retain an undelivered DOWN and the latest
// UP. Repeated flaps may coalesce, but cannot erase an unseen disruption or
// leave the driver with a stale UP. A new DOWN cancels an undelivered UP.
type portChange struct {
	eq       *eventQueue
	down, up bool
}

func (m *Model) queuePortChange(up bool) {
	if m.portChangePending == nil {
		m.portChangePending = make(map[byte]*portChange)
	}
	for id, eq := range m.eqs {
		if eq.mask[0]&(1<<9) == 0 {
			continue
		}
		pending := m.portChangePending[id]
		if pending == nil || pending.eq != eq {
			pending = &portChange{eq: eq}
			m.portChangePending[id] = pending
		}
		pending.up = up
		if !up {
			pending.down = true
		}
	}
	if owner := m.dispatchOwner(); len(m.portChangePending) != 0 && owner.notifier != nil {
		owner.notifier.Notify()
	}
}

func (m *Model) flushPortChanges() error {
	for id, pending := range m.portChangePending {
		eq := pending.eq
		if m.eqs[id] != eq {
			delete(m.portChangePending, id)
			continue
		}
		for pending.down || pending.up {
			if eq.producer-eq.consumer >= uint32(1)<<eq.LogSize {
				break
			}
			subtype := byte(4)
			if pending.down {
				subtype = 1
			}
			var data [32]byte
			data[8] = 1 << 4 // local physical port 1
			if err := m.emitEvent(eq, 9, subtype, data); err != nil {
				return err
			}
			if pending.down {
				pending.down = false
			} else {
				pending.up = false
			}
		}
		if !pending.down && !pending.up {
			delete(m.portChangePending, id)
		}
	}
	return nil
}
