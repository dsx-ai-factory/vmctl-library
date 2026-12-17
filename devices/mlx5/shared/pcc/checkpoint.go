// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package pcc

import (
	"fmt"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/roce"
	"time"
)

// ResponderCheckpoint saves owned replies. Correlation keys are rederived from
// the validated packet; no runtime capability or callback belongs in this state.
type ResponderCheckpoint struct {
	Limit   int
	Timeout time.Duration
	Queue   []ReplyCheckpoint
}
type ReplyCheckpoint struct {
	Packet    roce.Packet
	Arrival   time.Time
	Timestamp uint32
}

func (r *Responder) CheckpointReady() error {
	if r == nil {
		return nil
	}
	if r.limit < 1 || r.limit > 256 || r.timeout <= 0 || r.timeout > time.Second || len(r.queue) > r.limit {
		return fmt.Errorf("invalid PCC responder checkpoint bounds")
	}
	seen := map[replyKey]bool{}
	for i, pending := range r.queue {
		key, err := checkpointReplyKey(pending.packet)
		if err != nil {
			return fmt.Errorf("PCC reply %d: %w", i, err)
		}
		if pending.arrival.IsZero() || key != pending.key || seen[key] {
			return fmt.Errorf("invalid or duplicate PCC reply %d", i)
		}
		seen[key] = true
	}
	return nil
}
func checkpointReplyKey(packet roce.Packet) (replyKey, error) {
	id, err := Identity(packet)
	if err != nil {
		return replyKey{}, err
	}
	if _, err := Response(packet, 0, 0, packet.DSCP); err != nil {
		return replyKey{}, err
	}
	return replyKey{id, packet.SourceMAC, packet.SourceIP, packet.SourcePort}, nil
}
func (r *Responder) Checkpoint(at time.Time) (*ResponderCheckpoint, error) {
	if r == nil {
		return nil, nil
	}
	if at.IsZero() {
		return nil, fmt.Errorf("missing PCC capture clock")
	}
	if err := r.CheckpointReady(); err != nil {
		return nil, err
	}
	result := &ResponderCheckpoint{Limit: r.limit, Timeout: r.timeout, Queue: make([]ReplyCheckpoint, len(r.queue))}
	for i, pending := range r.queue {
		packet := pending.packet
		packet.Payload = append([]byte(nil), packet.Payload...)
		result.Queue[i] = ReplyCheckpoint{packet, at.Add(pending.arrival.Sub(at)), pending.timestamp}
	}
	return result, nil
}
func RestoreResponder(state *ResponderCheckpoint) (*Responder, error) {
	if state == nil {
		return nil, nil
	}
	restored, err := NewResponder(state.Limit, state.Timeout)
	if err != nil {
		return nil, err
	}
	if len(state.Queue) > state.Limit {
		return nil, fmt.Errorf("PCC reply checkpoint exceeds queue capacity")
	}
	for i, pending := range state.Queue {
		before := restored.Pending()
		if err := restored.Enqueue(pending.Packet, pending.Arrival, pending.Timestamp); err != nil {
			return nil, fmt.Errorf("PCC reply %d: %w", i, err)
		}
		if restored.Pending() != before+1 {
			return nil, fmt.Errorf("duplicate PCC reply checkpoint %d", i)
		}
	}
	return restored, nil
}
func (r *Responder) RebaseCheckpointClock(from, to time.Time) {
	if r == nil {
		return
	}
	for i := range r.queue {
		r.queue[i].arrival = to.Add(r.queue[i].arrival.Sub(from))
	}
}
