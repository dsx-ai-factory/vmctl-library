// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/NVIDIA/vmctl/internal/diagnostic"
	"io"
)

// The daemon owns power state. This attachment has only a cancellable watcher;
// quiesce it during capture and reacquire its authorized handle on resume.
type policyCheckpoint struct {
	stop, start func()
	stopped     bool
}
type policyCheckpointState struct {
	Version int `json:"version"`
}

func policyCheckpointError(err error) error {
	return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "power controller checkpoint is invalid", Cause: err}
}
func (c *policyCheckpoint) Freeze(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return policyCheckpointError(err)
	}
	c.stop()
	c.stopped = true
	return nil
}
func (c *policyCheckpoint) Serialize() (json.RawMessage, error) {
	return json.RawMessage(`{"version":1}`), nil
}
func (c *policyCheckpoint) Deserialize(data json.RawMessage) error {
	var s policyCheckpointState
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&s); err != nil {
		return policyCheckpointError(err)
	}
	var extra any
	if err := d.Decode(&extra); err != io.EOF {
		return policyCheckpointError(fmt.Errorf("expected one power controller checkpoint JSON value"))
	}
	if s.Version != 1 {
		return policyCheckpointError(fmt.Errorf("unsupported checkpoint version %d", s.Version))
	}
	return nil
}
func (c *policyCheckpoint) Resume(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return policyCheckpointError(err)
	}
	if c.stopped {
		c.start()
		c.stopped = false
	}
	return nil
}
