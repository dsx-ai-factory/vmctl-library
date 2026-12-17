// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/NVIDIA/vmctl/devices/rshim/endpoint"
	"github.com/NVIDIA/vmctl/devices/rshim/frontend"
	"github.com/NVIDIA/vmctl/devices/rshim/model"
	"github.com/NVIDIA/vmctl/devices/rshim/tmfifo"
	"sync/atomic"
)

type rshimCheckpoint struct {
	activeBoot *atomic.Bool
	board      *model.Board
	frontend   *frontend.Frontend
	stream     *endpoint.StreamState
	start      func() error
	stop       func()
}
type rshimState struct {
	Frontend json.RawMessage
	Stream   endpoint.StreamState
}

func (c *rshimCheckpoint) Freeze(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	// Refuse before cancellation: an in-progress installer must retain its
	// lifecycle owner rather than being canceled as a side effect of freeze.
	if err := c.board.CheckpointReady(); err != nil {
		return err
	}
	if c.activeBoot != nil && c.activeBoot.Load() {
		return fmt.Errorf("RShim installation is still active")
	}
	c.stop()
	c.stream.Reconnect = true
	return c.board.CheckpointReady()
}
func (c *rshimCheckpoint) Serialize() (json.RawMessage, error) {
	data, err := c.frontend.Serialize()
	if err != nil {
		return nil, err
	}
	return json.Marshal(rshimState{data, *c.stream})
}
func (c *rshimCheckpoint) Deserialize(data json.RawMessage) error {
	var s rshimState
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	if len(s.Stream.Pending) > 1+(tmfifo.MaxPayload+7)/8 {
		return fmt.Errorf("RShim pending frame exceeds maximum size")
	}
	temporary := frontend.New(model.New("checkpoint validation"))
	if err := temporary.Deserialize(s.Frontend); err != nil {
		return err
	}
	if err := c.frontend.Deserialize(s.Frontend); err != nil {
		return err
	}
	*c.stream = s.Stream
	c.stream.Reconnect = true
	return nil
}
func (c *rshimCheckpoint) Resume(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return c.start()
}
