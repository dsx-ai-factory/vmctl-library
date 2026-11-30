// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import "encoding/binary"

type pccPriorityQueues struct {
	meta, sq, cq uint64
	next         []uint32
	apply        func(PCCProbePriority) error
}

// ProvisionPCCPriorityQueues reserves internal emulator queues addressed by
// the public setter's per-app/rank ABI. Queue numbers rank+1 and zero reserved
// control bytes are adapter policy, not undocumented hardware queue templates.
// These queues accept only priority updates, not general ASO operations.
// apply must mutate only serialized adapter state and must not reenter Processes.
func (p *Processes) ProvisionPCCPriorityQueues(owner uint16, id Handle, workers int, apply func(PCCProbePriority) error) error {
	if workers < 1 || workers > 128 || apply == nil {
		return ErrRange
	}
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
	if table.priority != nil {
		return ErrBusy
	}
	q := &pccPriorityQueues{meta: table.base | 1<<33, sq: table.base | 1<<34, cq: table.base | 1<<33 | 1<<34, next: make([]uint32, workers), apply: apply}
	round := func(n int) uint64 { return uint64((n + 4095) &^ 4095) }
	sq := make([]byte, round(workers*512))
	for rank := 0; rank < workers; rank++ {
		for slot := 0; slot < 4; slot++ {
			binary.BigEndian.PutUint32(sq[rank*512+slot*128+4:], uint32(rank+1)<<8|8)
		}
	}
	if err := memory.Map(q.meta, round(workers*64), Readable|Writable, nil); err != nil {
		return err
	}
	if err := memory.Map(q.sq, uint64(len(sq)), Readable|Writable, sq); err != nil {
		_ = memory.Unmap(q.meta)
		return err
	}
	if err := memory.Map(q.cq, round(workers*64), Readable, nil); err != nil {
		_ = memory.Unmap(q.sq)
		_ = memory.Unmap(q.meta)
		return err
	}
	table.priority = q
	return nil
}

// ringPCCPriority runs with the process lifecycle lock held by the interpreter.
func ringPCCPriority(entry process, application, queue, producer uint64) error {
	table := entry.pccTable
	if table == nil || table.priority == nil || application > 0xffff || uint16(table.base>>38) != uint16(application) {
		return ErrPermission
	}
	q := table.priority
	if queue == 0 || queue > uint64(len(q.next)) {
		return ErrPermission
	}
	rank := queue - 1
	sequence := q.next[rank]
	if sequence == ^uint32(0) || producer != uint64(2*((sequence&0xffff)+1)) {
		return ErrRange
	}
	memory := entry.memory
	memory.mu.Lock()
	defer memory.mu.Unlock()
	meta, err := memory.window(q.meta+rank*64, 4, Readable)
	if err != nil {
		return err
	}
	if binary.LittleEndian.Uint32(meta) != sequence+1 {
		return ErrRange
	}
	wqe, err := memory.window(q.sq+rank*512+uint64(sequence&3)*128, 128, Readable)
	if err != nil {
		return err
	}
	if binary.BigEndian.Uint16(wqe[1:3]) != uint16(sequence) || binary.BigEndian.Uint32(wqe[4:8]) != uint32(queue)<<8|8 {
		return ErrRange
	}
	// Reject custom-header/other operations and mutations of sealed controls.
	for offset, value := range wqe {
		if offset >= 1 && offset < 3 || offset >= 4 && offset < 8 || offset >= 12 && offset < 16 || offset >= 20 && offset < 24 || offset >= 88 && offset < 92 {
			continue
		}
		if value != 0 {
			return ErrRange
		}
	}
	update, err := DecodePCCProbePriority(wqe)
	if err != nil {
		return err
	}
	live := false
	for _, qpn := range table.hints {
		if qpn == update.QPN {
			live = true
			break
		}
	}
	if !live {
		return ErrPermission
	}
	completion, err := memory.window(q.cq+rank*64, 64, Readable)
	if err != nil {
		return err
	}
	if err := q.apply(update); err != nil {
		return err
	}
	clear(completion)
	binary.BigEndian.PutUint32(completion[56:60], uint32(queue))
	binary.BigEndian.PutUint16(completion[60:62], uint16(sequence*2))
	q.next[rank]++
	return nil
}
