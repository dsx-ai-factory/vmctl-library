// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"sort"
	"time"
)

// PCCProbeID is an adapter-owned correlation identity, not a vendor wire layout.
// Process handles and sequence numbers must not be recycled while old network
// responses may remain in flight. A process has at most one tracker lifetime.
type PCCProbeID struct {
	Owner    uint16
	Process  Handle
	Sequence uint64
}

type PCCProbeResult struct {
	Flow                                       uint64
	Sent, RemoteReceived, RemoteSent, Received uint32 // nanoseconds modulo 2^32
}

type pccProbe struct {
	flow          uint64
	queued, sent  time.Time
	sentTimestamp uint32
	result        *PCCProbeResult
}

// PCCProbes tracks bounded, one-per-flow requests through queueing, actual link
// acceptance and response publication. It neither emits packets nor creates RTT
// measurements. The adapter validates peer identity and packet framing first,
// supplies real timestamps, and serializes all calls on its event loop.
type PCCProbes struct {
	owner   uint16
	process Handle
	next    uint64
	limit   int
	timeout time.Duration
	closed  bool
	pending map[PCCProbeID]pccProbe
	flows   map[uint64]PCCProbeID
}

func NewPCCProbes(owner uint16, process Handle, limit int, timeout time.Duration) (*PCCProbes, error) {
	if owner == 0 || process == 0 || limit < 1 || limit > 256 || timeout <= 0 || timeout > time.Second {
		return nil, ErrRange
	}
	return &PCCProbes{owner: owner, process: process, limit: limit, timeout: timeout, pending: make(map[PCCProbeID]pccProbe), flows: make(map[uint64]PCCProbeID)}, nil
}

func (p *PCCProbes) Reserve(flow uint64, now time.Time) (PCCProbeID, error) {
	if p == nil || p.closed {
		return PCCProbeID{}, ErrClosed
	}
	if flow == 0 || now.IsZero() {
		return PCCProbeID{}, ErrRange
	}
	if _, ok := p.flows[flow]; ok {
		return PCCProbeID{}, ErrBusy
	}
	if len(p.pending) >= p.limit || p.next == ^uint64(0) {
		return PCCProbeID{}, ErrLimit
	}
	p.next++
	id := PCCProbeID{p.owner, p.process, p.next}
	p.pending[id] = pccProbe{flow: flow, queued: now}
	p.flows[flow] = id
	return id, nil
}

// MarkSent is called only after the link accepts the request. Merely queueing a
// probe must not make an unsolicited response eligible for an RTT event.
func (p *PCCProbes) MarkSent(id PCCProbeID, now time.Time, timestamp uint32) error {
	if p == nil || p.closed {
		return ErrClosed
	}
	r, ok := p.pending[id]
	if !ok {
		return ErrPermission
	}
	if !r.sent.IsZero() {
		return ErrBusy
	}
	if now.Before(r.queued) {
		return ErrRange
	}
	if now.Sub(r.queued) >= p.timeout {
		p.remove(id, r)
		return ErrClosed
	}
	r.sent = now
	r.sentTimestamp = timestamp
	p.pending[id] = r
	return nil
}

// Transmit attempts queued requests once in reservation order. The adapter
// constructs the packet from the ID and live flow, and returns true only when
// its link accepts that packet. Rejected sends remain queued; accepted sends
// become eligible for response correlation and are never retransmitted here.
// Timestamp is the adapter's nanosecond clock at now. The callback must not
// reenter p or deliver responses synchronously.
func (p *PCCProbes) Transmit(now time.Time, timestamp uint32, send func(PCCProbeID, uint64) bool) (int, error) {
	if p == nil || p.closed {
		return 0, ErrClosed
	}
	if now.IsZero() || send == nil {
		return 0, ErrRange
	}
	ids := make([]PCCProbeID, 0, len(p.pending))
	for id, r := range p.pending {
		if r.sent.IsZero() {
			// Preflight all clocks before invoking any side-effecting callback.
			if now.Before(r.queued) {
				return 0, ErrRange
			}
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i].Sequence < ids[j].Sequence })
	accepted := 0
	for _, id := range ids {
		r := p.pending[id]
		if now.Sub(r.queued) >= p.timeout {
			p.remove(id, r)
			continue
		}
		if !send(id, r.flow) {
			continue
		}
		r.sent, r.sentTimestamp = now, timestamp
		p.pending[id] = r
		accepted++
	}
	return accepted, nil
}

// Complete retains the first measured result if publication is backpressured.
// Retries cannot move its receive timestamp, and successful publication retires
// the correlation ID so duplicate packets cannot generate another event.
func (p *PCCProbes) Complete(id PCCProbeID, now time.Time, received, remoteReceived, remoteSent uint32, publish func(PCCProbeResult) error) error {
	if p == nil || p.closed {
		return ErrClosed
	}
	r, ok := p.pending[id]
	if !ok {
		return ErrPermission
	}
	if r.sent.IsZero() {
		return ErrPermission
	}
	if publish == nil || now.Before(r.sent) {
		return ErrRange
	}
	if r.result == nil {
		if now.Sub(r.sent) >= p.timeout {
			p.remove(id, r)
			return ErrClosed
		}
		result := PCCProbeResult{r.flow, r.sentTimestamp, remoteReceived, remoteSent, received}
		r.result = &result
		p.pending[id] = r
	} else if r.result.RemoteReceived != remoteReceived || r.result.RemoteSent != remoteSent {
		return ErrPermission
	}
	if err := publish(*r.result); err != nil {
		return err
	}
	p.remove(id, r)
	return nil
}

// Retry publishes retained measurements without requiring another network
// packet. Queued and unanswered probes are never completed here. Each ready
// result is attempted once, in request order; a blocked flow does not prevent
// other worker queues from progressing. The callback must not reenter p.
// The first error is returned after all ready results have been attempted.
func (p *PCCProbes) Retry(publish func(PCCProbeResult) error) error {
	if p == nil || p.closed {
		return ErrClosed
	}
	if publish == nil {
		return ErrRange
	}
	ids := make([]PCCProbeID, 0, len(p.pending))
	for id, r := range p.pending {
		if r.result != nil {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i].Sequence < ids[j].Sequence })
	var first error
	for _, id := range ids {
		r := p.pending[id]
		if err := publish(*r.result); err != nil {
			if first == nil {
				first = err
			}
			continue
		}
		p.remove(id, r)
	}
	return first
}

func (p *PCCProbes) remove(id PCCProbeID, r pccProbe) { delete(p.pending, id); delete(p.flows, r.flow) }
func (p *PCCProbes) RemoveFlow(flow uint64) {
	if p == nil {
		return
	}
	if id, ok := p.flows[flow]; ok {
		p.remove(id, p.pending[id])
	}
}
func (p *PCCProbes) Expire(now time.Time) {
	if p == nil || p.closed {
		return
	}
	for id, r := range p.pending {
		start := r.sent
		if start.IsZero() {
			start = r.queued
		}
		if r.result == nil && now.Sub(start) >= p.timeout {
			p.remove(id, r)
		}
	}
}
func (p *PCCProbes) Close() {
	if p != nil {
		p.closed = true
		clear(p.pending)
		clear(p.flows)
	}
}
func (p *PCCProbes) Pending() int {
	if p == nil {
		return 0
	}
	return len(p.pending)
}

// Contains lets the wire adapter release packet snapshots when correlation
// ownership ends through publication, expiration, flow removal or teardown.
func (p *PCCProbes) Contains(id PCCProbeID) bool {
	if p == nil || p.closed {
		return false
	}
	_, ok := p.pending[id]
	return ok
}
