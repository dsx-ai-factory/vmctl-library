// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: MIT
package vsc

import (
	"encoding/json"
	"fmt"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/checkpointjson"
	"time"
)

type checkpointState struct {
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
	return json.Marshal(checkpointState{g.chip, g.space, g.ticket, g.semaphore, g.address, g.data, g.icmdSemaphore, g.command, g.flashSemaphore, g.flashActivity, g.icmdActivity, g.mailbox})
}
func (g *Gateway) PrepareRestore(data json.RawMessage) (func(), error) {
	var s checkpointState
	if err := checkpointjson.Decode(data, &s); err != nil {
		return nil, err
	}
	if s.Chip != g.chip || s.Command&1 != 0 {
		return nil, fmt.Errorf("invalid VSC checkpoint identity or command state")
	}
	return func() {
		g.space, g.ticket, g.semaphore, g.address, g.data = s.Space, s.Ticket, s.Semaphore, s.Address, s.Data
		g.icmdSemaphore, g.command, g.flashSemaphore = s.ICMD, s.Command, s.FlashSemaphore
		g.flashActivity, g.icmdActivity, g.mailbox = s.FlashActivity, s.ICMDActivity, s.Mailbox
	}, nil
}
