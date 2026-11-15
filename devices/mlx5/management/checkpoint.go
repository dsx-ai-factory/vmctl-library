// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package management

import (
	"encoding/json"
	"fmt"
	"time"
)

type gatewayCheckpoint struct {
	Space, Ticket, Semaphore, Address, Data uint32
	ICMD, Command                           uint32
	Mailbox                                 [MailboxSize]byte
	Sequence                                uint64
	IdleRemaining                           time.Duration
}

func (g *Gateway) CheckpointReady() error {
	g.poll()
	if g.pending != 0 {
		return fmt.Errorf("mlx5 management command is still outstanding")
	}
	return nil
}
func (g *Gateway) Serialize() (json.RawMessage, error) {
	if err := g.CheckpointReady(); err != nil {
		return nil, err
	}
	remaining := max(time.Duration(0), icmdIdleTimeout-time.Since(g.icmdActivity))
	return json.Marshal(gatewayCheckpoint{g.space, g.ticket, g.semaphore, g.address, g.data, g.icmdSemaphore, g.command, g.mailbox, g.sequence, remaining})
}
func (g *Gateway) Deserialize(data json.RawMessage) error {
	var v gatewayCheckpoint
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	if v.IdleRemaining < 0 || v.IdleRemaining > icmdIdleTimeout {
		return fmt.Errorf("invalid mlx5 management checkpoint deadline")
	}
	g.space, g.ticket, g.semaphore, g.address, g.data = v.Space, v.Ticket, v.Semaphore, v.Address, v.Data
	g.icmdSemaphore, g.command, g.mailbox, g.sequence = v.ICMD, v.Command, v.Mailbox, v.Sequence
	g.icmdActivity = time.Now().Add(v.IdleRemaining - icmdIdleTimeout)
	g.pending = 0
	g.destination = ""
	return nil
}
