// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package pcc

import (
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/roce"
	"time"
)

type request struct {
	flow   uint64
	packet roce.Packet
	frame  []byte
}

// Transport owns immutable request/peer snapshots alongside the bounded
// correlation tracker. All calls and callbacks run on the adapter event loop.
type Transport struct {
	tracker  *dpa.PCCProbes
	requests map[dpa.PCCProbeID]request
}

func NewTransport(tracker *dpa.PCCProbes) *Transport {
	return &Transport{tracker: tracker, requests: make(map[dpa.PCCProbeID]request)}
}

func (t *Transport) Queue(flow uint64, path roce.Packet, now time.Time) (dpa.PCCProbeID, error) {
	if t == nil || t.tracker == nil {
		return dpa.PCCProbeID{}, dpa.ErrClosed
	}
	// Validate the complete packet before reserving correlation capacity.
	probe, err := Request(path, dpa.PCCProbeID{Owner: 1, Process: 1, Sequence: 1})
	if err != nil {
		return dpa.PCCProbeID{}, err
	}
	if _, err = roce.Encode(probe); err != nil {
		return dpa.PCCProbeID{}, err
	}
	t.collect()
	id, err := t.tracker.Reserve(flow, now)
	if err != nil {
		return dpa.PCCProbeID{}, err
	}
	probe, err = Request(path, id)
	if err != nil {
		t.tracker.RemoveFlow(flow)
		return dpa.PCCProbeID{}, err
	}
	frame, err := roce.Encode(probe)
	if err != nil {
		t.tracker.RemoveFlow(flow)
		return dpa.PCCProbeID{}, err
	}
	t.requests[id] = request{flow: flow, packet: probe, frame: frame}
	return id, nil
}

func (t *Transport) Transmit(now time.Time, timestamp uint32, send func(uint64, []byte) bool) (int, error) {
	if t == nil || t.tracker == nil {
		return 0, dpa.ErrClosed
	}
	if send == nil {
		return 0, dpa.ErrRange
	}
	defer t.collect()
	return t.tracker.Transmit(now, timestamp, func(id dpa.PCCProbeID, flow uint64) bool {
		r, ok := t.requests[id]
		if !ok || r.flow != flow {
			return false
		}
		// A link consumer cannot mutate the snapshot used to match the reply.
		return send(flow, append([]byte(nil), r.frame...))
	})
}

func (t *Transport) Receive(packet roce.Packet, now time.Time, timestamp uint32, publish func(dpa.PCCProbeResult) error) error {
	if t == nil || t.tracker == nil {
		return dpa.ErrClosed
	}
	defer t.collect()
	id, err := Identity(packet)
	if err != nil {
		return err
	}
	r, ok := t.requests[id]
	if !ok {
		return dpa.ErrPermission
	}
	received, sent, err := Match(r.packet, packet)
	if err != nil {
		return dpa.ErrPermission
	}
	return t.tracker.Complete(id, now, timestamp, received, sent, publish)
}

func (t *Transport) Retry(publish func(dpa.PCCProbeResult) error) error {
	if t == nil || t.tracker == nil {
		return dpa.ErrClosed
	}
	defer t.collect()
	return t.tracker.Retry(publish)
}

func (t *Transport) collect() {
	for id := range t.requests {
		if !t.tracker.Contains(id) {
			delete(t.requests, id)
		}
	}
}
func (t *Transport) Expire(now time.Time)   { t.tracker.Expire(now); t.collect() }
func (t *Transport) RemoveFlow(flow uint64) { t.tracker.RemoveFlow(flow); t.collect() }
func (t *Transport) Close()                 { t.tracker.Close(); clear(t.requests) }
func (t *Transport) Pending() int           { t.collect(); return len(t.requests) }
