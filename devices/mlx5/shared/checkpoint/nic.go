// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: MIT

// Package checkpoint composes the shared mlx5 native checkpoint lifecycle.
package checkpoint

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/checkpointjson"

	"github.com/NVIDIA/vmctl/devices/mlx5/shared/firmware"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/functionpeer"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/model"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/vsc"
	"github.com/NVIDIA/vmctl/internal/diagnostic"
)

// NIC's hooks only stop/join or restart this attachment's firmware worker.
// They must never wait for another frontend callback or another attachment.
type NIC struct {
	Model                               *model.Model
	Gateway                             *vsc.Gateway
	Control                             *functionpeer.Endpoint
	Firmware                            *firmware.Controller
	StopWorker                          func()
	StartWorker                         func(resume bool)
	restored, stopped, reconnectPending bool
	captured                            *CapturedNIC
}
type state struct {
	Version                           int
	Model, Gateway, Control, Firmware json.RawMessage `json:",omitempty"`
}

func failure(err error) error {
	return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "mlx5 native checkpoint failed", Cause: err}
}
func (c *NIC) Restored() bool { return c.restored }
func (c *NIC) Freeze(ctx context.Context) error {
	c.captured = nil
	c.Model.BeginCheckpointFreeze()
	if c.Gateway != nil {
		c.Gateway.BeginCheckpointFreeze()
	}
	if err := ctx.Err(); err != nil {
		return failure(err)
	}
	if err := c.Model.CheckpointReady(); err != nil {
		return err
	}
	if c.Gateway != nil {
		if err := c.Gateway.CheckpointReady(); err != nil {
			return failure(err)
		}
	}
	if c.Firmware != nil {
		if err := c.Firmware.CheckpointReady(); err != nil {
			return failure(err)
		}
	}
	if c.Control != nil {
		if err := c.Control.CheckpointReady(); err != nil {
			return failure(err)
		}
	}
	if c.StopWorker != nil {
		c.StopWorker()
		c.stopped = true
	}
	// Capture owns data only after all execution domains are quiescent.
	if err := c.Model.Freeze(ctx); err != nil {
		return err
	}
	captured, err := c.capture(ctx)
	if err != nil {
		return err
	}
	c.captured = captured
	return nil
}

// CapturedNIC contains only detached model data and component state. It has
// no source NIC, worker hooks or connection handles.
type CapturedNIC struct {
	model      *model.CapturedState
	components state
}

func (c *NIC) capture(ctx context.Context) (*CapturedNIC, error) {
	captured, err := c.Model.CaptureConfiguration(ctx)
	if err != nil {
		return nil, err
	}
	s := state{Version: 1}
	if c.Gateway != nil {
		if s.Gateway, err = c.Gateway.Serialize(); err != nil {
			return nil, failure(err)
		}
	}
	if c.Control != nil {
		if s.Control, err = c.Control.Serialize(); err != nil {
			return nil, failure(err)
		}
	}
	if c.Firmware != nil {
		if s.Firmware, err = c.Firmware.Serialize(); err != nil {
			return nil, failure(err)
		}
	}
	return &CapturedNIC{model: captured, components: s}, nil
}

func (c *CapturedNIC) Serialize() (json.RawMessage, error) {
	s := c.components
	var err error
	s.Model, err = c.model.Serialize()
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(s)
	if err != nil {
		return nil, failure(err)
	}
	return encodeState(data)
}

func (c *NIC) Serialize() (json.RawMessage, error) {
	if c.captured != nil {
		return c.captured.Serialize()
	}
	// Compatibility for direct callers. Native checkpoint control calls Freeze
	// first; its serialization path never reaches a live component.
	ctx := context.Background()
	var data json.RawMessage
	err := c.Freeze(ctx)
	if err == nil {
		data, err = c.captured.Serialize()
	}
	// Even a rejected freeze may have paused clocks or stopped the worker.
	if resumeErr := c.Resume(ctx); resumeErr != nil {
		return nil, errors.Join(err, resumeErr)
	}
	return data, err
}
func (c *NIC) Deserialize(data json.RawMessage) error {
	data, err := decodeState(data)
	if err != nil {
		return failure(err)
	}
	var s state
	if err := checkpointjson.DecodeBounded(data, &s, checkpointjson.ExpandedLimit); err != nil {
		return failure(err)
	}
	if s.Version != 1 || (len(s.Gateway) != 0) != (c.Gateway != nil) || (len(s.Control) != 0) != (c.Control != nil) || (len(s.Firmware) != 0) != (c.Firmware != nil) {
		return failure(fmt.Errorf("checkpoint component layout differs"))
	}
	commitModel, err := c.Model.PrepareRestore(s.Model)
	if err != nil {
		return err
	}
	commits := []func(){commitModel}
	if c.Gateway != nil {
		commit, err := c.Gateway.PrepareRestore(s.Gateway)
		if err != nil {
			return failure(err)
		}
		commits = append(commits, commit)
	}
	if c.Control != nil {
		commit, err := c.Control.PrepareRestore(s.Control)
		if err != nil {
			return failure(err)
		}
		commits = append(commits, commit)
	}
	if c.Firmware != nil {
		commit, err := c.Firmware.PrepareRestore(s.Firmware)
		if err != nil {
			return failure(err)
		}
		commits = append(commits, commit)
	}
	for _, commit := range commits {
		commit()
	}
	c.captured = nil
	c.restored = true
	c.reconnectPending = true
	return nil
}
func (c *NIC) Resume(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return failure(err)
	}
	if c.reconnectPending && c.Control != nil {
		if err := c.Control.ResumeCheckpoint(); err != nil {
			return failure(err)
		}
	}
	if (c.reconnectPending || c.stopped) && c.StartWorker != nil {
		c.StartWorker(true)
		c.stopped = false
	}
	if c.Gateway != nil {
		c.Gateway.ResumeCheckpoint()
	}
	if err := c.Model.Resume(ctx); err != nil {
		return err
	}
	c.reconnectPending = false
	c.captured = nil
	return nil
}
