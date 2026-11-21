// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: MIT
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"

	"github.com/NVIDIA/vmctl/internal/diagnostic"
)

// GPU checkpoints deliberately restore volatile fabric observations as blank.
// Identity and wiring are still reconstructed from the pinned stack definition.
type gpuCheckpoint struct {
	link        *fabricLink
	stop, start func()
	stopped     bool
	captured    *gpuCheckpointState
}
type gpuCheckpointState struct {
	Version int    `json:"version"`
	Policy  string `json:"policy"`
	GUID    uint64 `json:"fabric_guid"`
}

func gpuCheckpointError(err error) error {
	return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "GPU checkpoint is invalid", Cause: err}
}
func (c *gpuCheckpoint) Freeze(ctx context.Context) error {
	c.captured = nil
	if err := ctx.Err(); err != nil {
		return gpuCheckpointError(err)
	}
	if c.stop != nil {
		c.stop()
		c.stopped = true
	}
	c.captured = &gpuCheckpointState{1, "reset-to-blank", c.link.guid}
	return nil
}
func (c *gpuCheckpoint) Serialize() (json.RawMessage, error) {
	if c.captured == nil {
		return nil, gpuCheckpointError(fmt.Errorf("GPU capture requires a successful freeze"))
	}
	data, err := json.Marshal(c.captured)
	if err != nil {
		return nil, gpuCheckpointError(err)
	}
	return data, nil
}
func (c *gpuCheckpoint) Deserialize(data json.RawMessage) error {
	var s gpuCheckpointState
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&s); err != nil {
		return gpuCheckpointError(err)
	}
	var extra any
	if err := d.Decode(&extra); err != io.EOF {
		return gpuCheckpointError(fmt.Errorf("expected one GPU checkpoint JSON value"))
	}
	if s.Version != 1 || s.Policy != "reset-to-blank" || s.GUID != c.link.guid {
		return gpuCheckpointError(fmt.Errorf("checkpoint version, blank-state policy or fabric GUID differs"))
	}
	c.link.fabric.Blank()
	c.link.helloDue.Store(true)
	c.link.ignored = 0
	c.captured = nil
	return nil
}
func (c *gpuCheckpoint) Resume(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return gpuCheckpointError(err)
	}
	if c.stopped && c.start != nil {
		c.start()
		c.stopped = false
	}
	c.captured = nil
	return nil
}
