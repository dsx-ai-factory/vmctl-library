// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import "encoding/binary"

const pccTableBase uint64 = 0x0400000000000000
const pccHintBase uint64 = 0x0400000800000000

type pccTable struct {
	priority   *pccPriorityQueues
	capacity   int
	base, hint uint64
	hints      map[uint32]uint32 // Flow tag -> live QPN; zero is a retired tombstone.
}

// ProvisionPCCTable reserves the bounded application-zero, normal-mode table
// used by the public CX9 worker. Generation-one flow tags select 128-byte
// entries; hints start absent (read-only zero validity bits). Extended mode,
// and recycled generations require separate provisioning.
// One table per process prevents independent bindings aliasing flow state.
func (p *Processes) ProvisionPCCTable(owner uint16, id Handle, capacity int) error {
	return p.ProvisionPCCTableForApplication(owner, id, 0, capacity)
}

// ProvisionPCCTableForApplication uses the public per-app table addressing:
// bit58 | application<<38, with hint storage selected by bit35.
// Only one normal-mode application table is admitted per process.
func (p *Processes) ProvisionPCCTableForApplication(owner uint16, id Handle, application uint16, capacity int) error {
	tableBase := pccTableBase | uint64(application)<<38
	hintBase := tableBase | 1<<35
	if capacity < 1 || capacity > 256 {
		return ErrRange
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	memory, err := p.lookup(owner, id)
	if err != nil {
		return err
	}
	entry := p.entries[id]
	if entry.pccTable != nil {
		return ErrBusy
	}
	round := func(n uint64) uint64 { return (n + 4095) &^ 4095 }
	if err := memory.Map(tableBase, round(uint64(capacity+1)*128), Readable|Writable, nil); err != nil {
		return err
	}
	if err := memory.Map(hintBase, round(uint64(8192+capacity+1)*8), Readable, nil); err != nil {
		_ = memory.Unmap(tableBase)
		return err
	}
	entry.pccTable = &pccTable{capacity: capacity, base: tableBase, hint: hintBase, hints: make(map[uint32]uint32)}
	p.entries[id] = entry
	return nil
}

// SetPCCFlowHint publishes adapter-owned metadata in the public read-only
// hint ABI: little-endian valid bit31, DSCP bits25..30, then a 24-bit QPN.
// The adapter must own this flow and support operations exposed by validity
// (including priority ASO) before publishing. Guest writes remain forbidden.
// Bits16..19 select algorithm15, the public worker's default/no user-slot
// sentinel. Zero would silently select user algorithm slot0. Explicit per-flow
// algorithm steering is not implemented by this metadata API.
// A tag cannot be redirected or reused after retirement in this table lifetime.
func (p *Processes) SetPCCFlowHint(owner uint16, id Handle, tag, qpn uint32, dscp byte) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	memory, err := p.lookup(owner, id)
	if err != nil {
		return err
	}
	table := p.entries[id].pccTable
	if table == nil {
		return ErrPermission
	}
	if tag>>13 != 1 || tag&8191 == 0 || tag&8191 > uint32(table.capacity) || qpn == 0 || qpn > 0xffffff || dscp > 63 {
		return ErrRange
	}
	if old, exists := table.hints[tag]; exists && old != qpn {
		return ErrBusy
	}
	var hint [8]byte
	binary.LittleEndian.PutUint32(hint[:4], 1<<31|uint32(dscp)<<25|15<<16)
	binary.LittleEndian.PutUint32(hint[4:], qpn)
	if err := writePCCFlowHint(memory, table, tag, hint); err != nil {
		return err
	}
	table.hints[tag] = qpn
	return nil
}

func (p *Processes) ClearPCCFlowHint(owner uint16, id Handle, tag uint32) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	memory, err := p.lookup(owner, id)
	if err != nil {
		return err
	}
	table := p.entries[id].pccTable
	if table == nil || table.hints[tag] == 0 {
		return ErrPermission
	}
	if err := writePCCFlowHint(memory, table, tag, [8]byte{}); err != nil {
		return err
	}
	table.hints[tag] = 0
	return nil
}

// This narrowly scoped adapter write bypasses only the hint region's guest
// write permission. Both lifecycle and address-space locks are held, so the
// worker cannot observe a partially updated valid/QPN pair.
func writePCCFlowHint(memory *Space, table *pccTable, tag uint32, hint [8]byte) error {
	memory.mu.Lock()
	defer memory.mu.Unlock()
	data, err := memory.window(table.hint+uint64(tag)*8, len(hint), Readable)
	if err != nil {
		return err
	}
	copy(data, hint[:])
	return nil
}

// ReleasePCCTable must follow adapter-side worker/event quiescence. Run and
// release serialize on the lifecycle lock; this does not drain queued work.
func (p *Processes) ReleasePCCTable(owner uint16, id Handle) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	memory, err := p.lookup(owner, id)
	if err != nil {
		return err
	}
	entry := p.entries[id]
	if entry.pccTable == nil {
		return ErrPermission
	}
	if q := entry.pccTable.priority; q != nil {
		for _, address := range []uint64{q.meta, q.sq, q.cq} {
			if err := memory.Unmap(address); err != nil {
				return err
			}
		}
	}
	if err := memory.Unmap(entry.pccTable.base); err != nil {
		return err
	}
	if err := memory.Unmap(entry.pccTable.hint); err != nil {
		return err
	}
	entry.pccTable = nil
	p.entries[id] = entry
	return nil
}
