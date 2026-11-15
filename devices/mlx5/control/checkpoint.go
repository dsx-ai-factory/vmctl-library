// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package control

import (
	"encoding/json"
	"fmt"
	"github.com/NVIDIA/vmctl/pkg/device"
)

type mailboxCheckpoint struct {
	Role          Role
	State         uint64
	Result        uint32
	Input, Output [WireSize]byte
}

// A submitted control operation must complete before its transport is stopped.
func (m *Mailbox) CheckpointReady() error {
	m.poll()
	if m.state == Busy {
		return fmt.Errorf("mlx5 control command is still outstanding")
	}
	return nil
}
func (m *Mailbox) Serialize() (json.RawMessage, error) {
	if err := m.CheckpointReady(); err != nil {
		return nil, err
	}
	return json.Marshal(mailboxCheckpoint{m.role, m.state, uint32(m.result), m.input, m.output})
}
func (m *Mailbox) Deserialize(data json.RawMessage) error {
	var v mailboxCheckpoint
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	if v.Role != m.role || v.State == Busy || v.State > Fault {
		return fmt.Errorf("invalid mlx5 control checkpoint")
	}
	m.state, m.result, m.input, m.output = v.State, device.SendResult(v.Result), v.Input, v.Output
	m.peer = ""
	m.request = Request{}
	return nil
}
