// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package vsc

import (
	"encoding/json"
	"fmt"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/checkpointjson"
	"time"
)

type checkpointState struct {
	CapturedAt                                    time.Time
	Chip, Space, Ticket, Semaphore, Address, Data uint32
	ICMD, Command, FlashSemaphore                 uint32
	FlashActivity, ICMDActivity                   time.Time
	Mailbox                                       [mailboxSize]byte
}

func (g *Gateway) CheckpointReady() error {
	// An outstanding asynchronous register operation belongs to a live peer or
	// firmware worker. Never turn an uncompleted operation into a success.
	if g.command&1 != 0 {
		return fmt.Errorf("checkpoint requires an idle VSC command mailbox")
	}
	return nil
}
func (g *Gateway) Serialize() (json.RawMessage, error) {
	if err := g.CheckpointReady(); err != nil {
		return nil, err
	}
	captured := g.checkpointFrozenAt
	if captured.IsZero() {
		captured = time.Now()
	}
	return json.Marshal(checkpointState{captured, g.chip, g.space, g.ticket, g.semaphore, g.address, g.data, g.icmdSemaphore, g.command, g.flashSemaphore, checkpointActivity(g.flashActivity, captured), checkpointActivity(g.icmdActivity, captured), g.mailbox})
}
func (g *Gateway) PrepareRestore(data json.RawMessage) (func(), error) {
	if err := g.CheckpointReady(); err != nil {
		return nil, err
	}
	var s checkpointState
	if err := checkpointjson.Decode(data, &s); err != nil {
		return nil, err
	}
	if s.CapturedAt.IsZero() || s.Chip != g.chip || s.Command&1 != 0 {
		return nil, fmt.Errorf("invalid VSC checkpoint identity or command state")
	}
	return func() {
		g.space, g.ticket, g.semaphore, g.address, g.data = s.Space, s.Ticket, s.Semaphore, s.Address, s.Data
		g.icmdSemaphore, g.command, g.flashSemaphore = s.ICMD, s.Command, s.FlashSemaphore
		g.flashActivity, g.icmdActivity, g.mailbox = s.FlashActivity, s.ICMDActivity, s.Mailbox
		g.checkpointFrozenAt = s.CapturedAt
	}, nil
}

// BeginCheckpointFreeze stops guest timeout accounting while the frontend is gated.
func (g *Gateway) BeginCheckpointFreeze() {
	if g.checkpointFrozenAt.IsZero() {
		g.checkpointFrozenAt = time.Now()
	}
}

// ResumeCheckpoint preserves the remaining semaphore idle lifetime across pauses.
func (g *Gateway) ResumeCheckpoint() {
	if g.checkpointFrozenAt.IsZero() {
		return
	}
	now := time.Now()
	if !g.flashActivity.IsZero() {
		g.flashActivity = now.Add(g.flashActivity.Sub(g.checkpointFrozenAt))
	}
	if !g.icmdActivity.IsZero() {
		g.icmdActivity = now.Add(g.icmdActivity.Sub(g.checkpointFrozenAt))
	}
	g.checkpointFrozenAt = time.Time{}
}

// Preserve monotonic elapsed time when JSON removes the monotonic clock reading.
func checkpointActivity(activity, origin time.Time) time.Time {
	if activity.IsZero() {
		return activity
	}
	return origin.Add(activity.Sub(origin))
}
