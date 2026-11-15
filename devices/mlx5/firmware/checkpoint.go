// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package firmware

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/NVIDIA/vmctl/devices/mlx5/control"
)

func (b *Boot) Freeze(ctx context.Context) error {
	if b.stopped == nil {
		return nil
	}
	select {
	case <-b.stopped:
		return b.Check()
	case <-ctx.Done():
		return ctx.Err()
	}
}
func (b *Boot) Serialize() (json.RawMessage, error) { return json.Marshal(b.current.Load()) }
func (b *Boot) Deserialize(data json.RawMessage) error {
	var c *control.Configuration
	if err := json.Unmarshal(data, &c); err != nil {
		return err
	}
	if c == nil {
		return fmt.Errorf("mlx5 checkpoint is missing boot configuration")
	}
	b.current.Store(c)
	return nil
}
func (a *Authority) Freeze(ctx context.Context) error {
	a.resume = true
	if a.cancel == nil {
		return nil
	}
	a.cancel()
	select {
	case <-a.stopped:
		a.cancel = nil
		return a.Check()
	case <-ctx.Done():
		return ctx.Err()
	}
}
func (a *Authority) Resume(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if a.cancel != nil || a.filesystem == nil {
		return nil
	}
	a.done, a.stopped = nil, nil
	a.reported = false
	a.result = nil
	return a.Start(a.filesystem, a.router)
}
