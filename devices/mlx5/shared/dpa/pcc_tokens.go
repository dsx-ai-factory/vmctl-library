// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

// PCCEvents binds outstanding event tokens to adapter-owned flow generations.
// The adapter serializes all methods on its device event loop and verifies CQ,
// process and flow ownership before Publish. No callback may reenter this object.
// Flow identities must not be recycled while the PCC session exists. Tokens may
// be reused only after completion, once the adapter's ordered worker transport
// guarantees that no old command for that token remains in flight.
type PCCEvents struct {
	nextToken uint16
	owner     uint16
	process   Handle
	limit     int
	pending   map[uint16]uint64
	closed    bool
}

func NewPCCEvents(owner uint16, process Handle, limit int) (*PCCEvents, error) {
	if owner == 0 || process == 0 || limit < 1 || limit > 65536 {
		return nil, ErrRange
	}
	return &PCCEvents{owner: owner, process: process, limit: limit, pending: make(map[uint16]uint64)}, nil
}

// Publish reserves a token before publishing CQ ownership. A failing publisher
// must leave the CQE unpublished; the reservation is rolled back for retry.
func (e *PCCEvents) Publish(token uint16, flow uint64, publish func() error) error {
	if e == nil || e.closed {
		return ErrClosed
	}
	if flow == 0 || publish == nil {
		return ErrRange
	}
	if _, exists := e.pending[token]; exists {
		return ErrBusy
	}
	if len(e.pending) >= e.limit {
		return ErrLimit
	}
	e.pending[token] = flow
	if err := publish(); err != nil {
		delete(e.pending, token)
		return err
	}
	return nil
}

// Apply consumes a token only after the adapter has applied all requested rate
// and probe effects to its still-live flow. Unsupported probe modes must fail,
// rather than silently acknowledging a partially applied command. A failure
// leaves the token pending for an ordered retry.
func (e *PCCEvents) Apply(owner uint16, process Handle, u CongestionUpdate, apply func(uint64, CongestionUpdate) error) error {
	if e == nil || e.closed {
		return ErrClosed
	}
	if owner != e.owner || process != e.process {
		return ErrPermission
	}
	flow, ok := e.pending[u.Token]
	if !ok {
		return ErrPermission
	}
	if u.ReciprocalRate == 0 || u.ProbeSlot > 3 || apply == nil {
		return ErrRange
	}
	if err := apply(flow, u); err != nil {
		return err
	}
	delete(e.pending, u.Token)
	return nil
}

// RemoveFlow revokes all outstanding events before a flow is destroyed.
func (e *PCCEvents) RemoveFlow(flow uint64) {
	if e == nil {
		return
	}
	for token, id := range e.pending {
		if id == flow {
			delete(e.pending, token)
		}
	}
}
func (e *PCCEvents) Close() {
	if e != nil {
		e.closed = true
		clear(e.pending)
	}
}
func (e *PCCEvents) Pending() int {
	if e == nil {
		return 0
	}
	return len(e.pending)
}

// PublishNext chooses a free 16-bit token in round-robin order. Token reuse has
// the same ordered-transport requirement as Publish. Failed publication neither
// consumes capacity nor advances the allocation cursor.
func (e *PCCEvents) PublishNext(flow uint64, publish func(uint16) error) (uint16, error) {
	if e == nil || e.closed {
		return 0, ErrClosed
	}
	if publish == nil {
		return 0, ErrRange
	}
	if len(e.pending) >= e.limit {
		return 0, ErrLimit
	}
	for n := 0; n < 65536; n++ {
		token := e.nextToken + uint16(n)
		if _, busy := e.pending[token]; busy {
			continue
		}
		if err := e.Publish(token, flow, func() error { return publish(token) }); err != nil {
			return 0, err
		}
		e.nextToken = token + 1
		return token, nil
	}
	return 0, ErrLimit
}
