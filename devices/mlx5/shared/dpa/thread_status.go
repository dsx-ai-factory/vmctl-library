// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import "encoding/binary"

// ThreadOperationalState values come from the MLX5_DPA_THREAD_OBJ_OPERATIONAL_STATE
// enum shipped in the public FlexIO 26.01.3154 SDK debug metadata. Rescheduling
// leaves an enabled thread running operationally while it waits for a trigger.
type ThreadOperationalState byte

const (
	ThreadInit ThreadOperationalState = iota
	ThreadRunning
	ThreadDone
	ThreadError
)

// ThreadStatus authenticates the live allocation and reports execution state.
// It does not imply PCC initialization, CQ delivery, or interrupt readiness.
func (p *Processes) ThreadStatus(owner uint16, id Handle, t *Thread) (ThreadOperationalState, error) {
	if t == nil {
		return 0, ErrRange
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.threadStatusLocked(owner, id, t)
}

func (p *Processes) threadStatusLocked(owner uint16, id Handle, t *Thread) (ThreadOperationalState, error) {
	memory, err := p.lookup(owner, id)
	if err != nil {
		return 0, err
	}
	if t.executionMemory != memory || t.executionProcess != id {
		return 0, ErrPermission
	}
	if t.allocation == nil || t.allocation.closed || !p.entries[id].threads[t.allocation] {
		return 0, ErrClosed
	}
	if t.fault != nil {
		return ThreadError, nil
	}
	if t.stopped && t.stopReason == ThreadFinished {
		return ThreadDone, nil
	}
	if !t.started {
		return ThreadInit, nil
	}
	return ThreadRunning, nil
}

// QueryThread emits the public 144-byte object query. The adapter supplies a
// reserved interrupt identity owned by this thread; it is not a readiness bit.
func (p *Processes) QueryThread(owner uint16, id Handle, t *Thread, interrupt uint16, out []byte) error {
	if t == nil || len(out) < 144 || interrupt == 0 {
		return ErrRange
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	state, err := p.threadStatusLocked(owner, id, t)
	if err != nil {
		return err
	}
	entry := p.entries[id]
	if entry.heap == nil {
		return ErrRange
	}
	clear(out[:144])
	binary.BigEndian.PutUint32(out[32:], entry.heap.wireID)
	binary.BigEndian.PutUint64(out[40:], t.startPC)
	binary.BigEndian.PutUint64(out[48:], t.startX[10])
	if t.started {
		out[58] = 1
	}
	out[59] = byte(state)
	out[57] = t.allocation.affinityType
	binary.BigEndian.PutUint16(out[70:], t.allocation.executionUnit)
	binary.BigEndian.PutUint16(out[68:], interrupt)
	binary.BigEndian.PutUint64(out[72:], t.allocation.context)
	return nil
}
