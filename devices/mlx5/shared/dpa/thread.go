// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import "fmt"

// ThreadStop is a non-returning public FlexIO thread syscall. Waiting requires
// a new DUAR trigger; Finished forbids triggers; Retrigger requests scheduling
// from the entry point without waiting for a DUAR. The adapter owns scheduling.
type ThreadStop struct{ Reason ThreadStopReason }
type ThreadStopReason byte

const (
	ThreadWaiting ThreadStopReason = iota
	ThreadFinished
	ThreadRetrigger
)

func (e *ThreadStop) Error() string { return fmt.Sprintf("DPA thread stopped: %d", e.Reason) }

// TriggerThread restarts a stopped thread from its initial register context,
// never from the instruction after the noreturn syscall. Device adapters must
// invoke it only for a real DUAR or a pending Retrigger scheduling request.
// Finished threads and stale process identities cannot be reactivated.
func (p *Processes) TriggerThread(owner uint16, id Handle, t *Thread) error {
	return p.startThread(owner, id, t, nil)
}

// StartThread explicitly activates a waiting thread with an optional argument.
// Administrative mailbox transitions use EnableThread instead; activation must
// correspond to a real notification or an explicitly invoked runtime entry.
func (p *Processes) StartThread(owner uint16, id Handle, t *Thread, argument *uint64) error {
	return p.startThread(owner, id, t, argument)
}

// EnableThread applies the administrative running state without supplying a
// completion interrupt. Public RPC setup enables the thread before copying its
// arguments, and only the subsequent CQ notification may execute the entry.
func (p *Processes) EnableThread(owner uint16, id Handle, t *Thread, argument *uint64) (bool, error) {
	if t == nil {
		return false, ErrRange
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	state, err := p.threadStatusLocked(owner, id, t)
	if err != nil {
		return false, err
	}
	if p.entries[id].exited || state == ThreadDone || state == ThreadError || !t.stopped {
		return false, ErrClosed
	}
	if argument != nil {
		t.startX[10] = *argument
	}
	t.started = true
	if t.pendingWake {
		p.restartThreadLocked(id, t)
		return true, nil
	}
	return false, nil
}

func (p *Processes) startThread(owner uint16, id Handle, t *Thread, argument *uint64) error {
	if t == nil {
		return ErrRange
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	memory, err := p.lookup(owner, id)
	if err != nil {
		return err
	}
	if t.executionMemory != memory || t.executionProcess != id {
		return ErrPermission
	}
	if t.allocation != nil && t.allocation.closed {
		return ErrClosed
	}
	if p.entries[id].exited {
		return ErrClosed
	}
	if t.fault != nil || !t.stopped || t.stopReason == ThreadFinished {
		return ErrClosed
	}
	if argument != nil {
		t.startX[10] = *argument
	}
	p.restartThreadLocked(id, t)
	return nil
}

func (p *Processes) restartThreadLocked(id Handle, t *Thread) {
	t.pendingWake = false
	t.X, t.PC = t.startX, t.startPC
	t.stopped = false
	// Refresh process defaults, but retain the UAR extension selected by this
	// worker on first entry. Every use still validates its binding generation.
	t.outbox = p.entries[id].defaultOutbox
	t.windows = [2]windowSelection{p.entries[id].defaultWindow, {}}
	t.started = true
}

// NotifyThread delivers an owned completion interrupt. Runnable threads retain
// one pending wakeup; waiting threads restart and require scheduling by caller.
// Multiple interrupts coalesce until the next entry, without executing inline.
func (p *Processes) NotifyThread(owner uint16, id Handle, t *Thread) (bool, error) {
	if t == nil {
		return false, ErrRange
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	state, err := p.threadStatusLocked(owner, id, t)
	if err != nil {
		return false, err
	}
	if p.entries[id].exited || state == ThreadDone || state == ThreadError {
		return false, ErrClosed
	}
	if !t.started || !t.stopped {
		t.pendingWake = true
		return false, nil
	}
	p.restartThreadLocked(id, t)
	return true, nil
}
