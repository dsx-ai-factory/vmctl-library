// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package pcc

import (
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/roce"
	"time"
)

type replyKey struct {
	id   dpa.PCCProbeID
	mac  [6]byte
	ip   [4]byte
	port uint16
}
type pendingReply struct {
	key       replyKey
	packet    roce.Packet
	arrival   time.Time
	timestamp uint32
}

// Responder is a bounded queue for the explicit emulator probe format. The
// adapter authorizes its local role and destination before calling Enqueue.
// Duplicate queued requests preserve the first receive time and packet.
type Responder struct {
	limit   int
	timeout time.Duration
	queue   []pendingReply
}

func NewResponder(limit int, timeout time.Duration) (*Responder, error) {
	if limit < 1 || limit > 256 || timeout <= 0 || timeout > time.Second {
		return nil, dpa.ErrRange
	}
	return &Responder{limit: limit, timeout: timeout}, nil
}

func (r *Responder) Enqueue(packet roce.Packet, now time.Time, timestamp uint32) error {
	if r == nil {
		return dpa.ErrClosed
	}
	if now.IsZero() {
		return dpa.ErrRange
	}
	id, err := Identity(packet)
	if err != nil {
		return err
	}
	if _, err := Response(packet, timestamp, timestamp, packet.DSCP); err != nil {
		return err
	}
	key := replyKey{id, packet.SourceMAC, packet.SourceIP, packet.SourcePort}
	for _, pending := range r.queue {
		if pending.key == key {
			return nil
		}
	}
	if len(r.queue) >= r.limit {
		return dpa.ErrLimit
	}
	packet.Payload = append([]byte(nil), packet.Payload...)
	r.queue = append(r.queue, pendingReply{key, packet, now, timestamp})
	return nil
}

// Transmit retries rejected packets with the original RX time and this call's
// actual TX time. It neither invents a response locally at the requester nor
// retains an already accepted reply. Calls and callbacks must be serialized.
func (r *Responder) Transmit(now time.Time, timestamp uint32, send func([]byte) bool) (int, error) {
	if r == nil {
		return 0, dpa.ErrClosed
	}
	if now.IsZero() || send == nil {
		return 0, dpa.ErrRange
	}
	for _, pending := range r.queue {
		if now.Before(pending.arrival) {
			return 0, dpa.ErrRange
		}
	}
	kept := r.queue[:0]
	accepted := 0
	for _, pending := range r.queue {
		if now.Sub(pending.arrival) >= r.timeout {
			continue
		}
		packet, err := Response(pending.packet, pending.timestamp, timestamp, pending.packet.DSCP)
		if err != nil {
			return accepted, err
		} // Validated at enqueue; immutable.
		frame, err := roce.Encode(packet)
		if err != nil {
			return accepted, err
		}
		if send(frame) {
			accepted++
		} else {
			kept = append(kept, pending)
		}
	}
	clear(r.queue[len(kept):])
	r.queue = kept
	return accepted, nil
}

func (r *Responder) Pending() int {
	if r == nil {
		return 0
	}
	return len(r.queue)
}
