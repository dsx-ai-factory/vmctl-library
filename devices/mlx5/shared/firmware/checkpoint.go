// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: MIT
package firmware

import (
	"encoding/json"
	"fmt"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/checkpointjson"
)

type checkpointState struct {
	Epoch              uint64
	Handle, NextHandle uint32
}

func (c *Controller) CheckpointReady() error {
	c.poll()
	if c.state != 0 || c.pending != 0 || len(c.data) != 0 || len(c.Requests) != 0 || len(c.Replies) != 0 {
		return fmt.Errorf("checkpoint requires an idle firmware update session")
	}
	return nil
}
func (c *Controller) Serialize() (json.RawMessage, error) {
	if err := c.CheckpointReady(); err != nil {
		return nil, err
	}
	return json.Marshal(checkpointState{c.epoch, c.handle, c.nextHandle})
}
func (c *Controller) PrepareRestore(data json.RawMessage) (func(), error) {
	var s checkpointState
	if err := checkpointjson.Decode(data, &s); err != nil {
		return nil, err
	}
	if s.Epoch == 0 || s.Handle == 0 || s.Handle > 0xffffff || s.NextHandle != s.Handle {
		return nil, fmt.Errorf("invalid firmware checkpoint handle")
	}
	return func() { c.Reset(); c.epoch, c.handle, c.nextHandle = s.Epoch, s.Handle, s.NextHandle }, nil
}
