// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package mlx5

import (
	"context"
	"encoding/json"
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
}
type nicCheckpointState struct{ Model, Boot, Mailbox, Gateway json.RawMessage }

func (c *nicCheckpoint) Freeze(ctx context.Context) error {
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
	return c.model.Freeze(ctx)
}
func (c *nicCheckpoint) Serialize() (json.RawMessage, error) {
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
	return json.Marshal(state)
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
	if c.rebind != nil {
		c.rebind()
	}
	return nil
}
func (c *nicCheckpoint) Resume(ctx context.Context) error {
	if c.authority != nil {
		if err := c.authority.Resume(ctx); err != nil {
			return err
		}
	}
	return c.model.Resume(ctx)
}
