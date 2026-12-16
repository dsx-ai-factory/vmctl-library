// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package mlx5

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/NVIDIA/vmctl/devices/mlx5/control"
	"github.com/NVIDIA/vmctl/devices/mlx5/firmware"
	"github.com/NVIDIA/vmctl/devices/mlx5/management"
	"github.com/NVIDIA/vmctl/devices/mlx5/model"
)

type nicCheckpoint struct {
	model     *model.Model
	boot      *firmware.Boot
	authority *firmware.Authority
	mailbox   *control.Mailbox
	gateway   *management.Gateway
	rebind    func()
	captured  *nicCheckpointState
}
type nicCheckpointState struct{ Model, Boot, Mailbox, Gateway json.RawMessage }

func (c *nicCheckpoint) Freeze(ctx context.Context) error {
	c.captured = nil
	if c.mailbox != nil {
		if err := c.mailbox.CheckpointReady(); err != nil {
			return err
		}
	}
	if c.gateway != nil {
		if err := c.gateway.CheckpointReady(); err != nil {
			return err
		}
	}
	if err := c.boot.Freeze(ctx); err != nil {
		return err
	}
	if c.authority != nil {
		if err := c.authority.Freeze(ctx); err != nil {
			return err
		}
	}
	if err := c.model.Freeze(ctx); err != nil {
		return err
	}
	state, err := c.capture()
	if err != nil {
		return err
	}
	c.captured = state
	return nil
}
func (c *nicCheckpoint) capture() (*nicCheckpointState, error) {
	var state nicCheckpointState
	var err error
	if state.Model, err = c.model.Serialize(); err != nil {
		return nil, err
	}
	if c.mailbox != nil {
		if state.Mailbox, err = c.mailbox.Serialize(); err != nil {
			return nil, err
		}
	}
	if c.gateway != nil {
		if state.Gateway, err = c.gateway.Serialize(); err != nil {
			return nil, err
		}
	}
	if c.mailbox != nil {
		if state.Boot, err = c.boot.Serialize(); err != nil {
			return nil, err
		}
	}
	return &state, nil
}

func (c *nicCheckpoint) Serialize() (json.RawMessage, error) {
	if c.captured == nil {
		return nil, fmt.Errorf("mlx5 capture requires a successful freeze")
	}
	return json.Marshal(c.captured)
}
func (c *nicCheckpoint) Deserialize(data json.RawMessage) error {
	var state nicCheckpointState
	if err := json.Unmarshal(data, &state); err != nil {
		return err
	}
	if c.mailbox != nil {
		if err := c.mailbox.Deserialize(state.Mailbox); err != nil {
			return err
		}
		if err := c.boot.Deserialize(state.Boot); err != nil {
			return err
		}
	}
	if c.gateway != nil {
		if err := c.gateway.Deserialize(state.Gateway); err != nil {
			return err
		}
	}
	if err := c.model.Deserialize(state.Model); err != nil {
		return err
	}
	c.captured = nil
	if c.rebind != nil {
		c.rebind()
	}
	return nil
}
func (c *nicCheckpoint) Resume(ctx context.Context) error {
	c.captured = nil
	if c.authority != nil {
		if err := c.authority.Resume(ctx); err != nil {
			return err
		}
	}
	return c.model.Resume(ctx)
}
