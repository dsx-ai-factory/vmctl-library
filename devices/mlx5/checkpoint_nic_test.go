// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: MIT
package mlx5

import (
	"bytes"
	"github.com/NVIDIA/vmctl/devices/mlx5/firmware"
	"github.com/NVIDIA/vmctl/devices/mlx5/model"
	"testing"
)

type checkpointMemory struct{}

func (checkpointMemory) Read(uint64, []byte) error  { return nil }
func (checkpointMemory) Write(uint64, []byte) error { return nil }

func TestFrozenNICEncodingDoesNotReachSource(t *testing.T) {
	m, err := model.New(checkpointMemory{})
	if err != nil {
		t.Fatal(err)
	}
	c := nicCheckpoint{model: m, boot: &firmware.Boot{}}
	if err := c.Freeze(t.Context()); err != nil {
		t.Fatal(err)
	}
	before, err := c.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	m.Close()
	c.model, c.boot, c.authority, c.mailbox, c.gateway = nil, nil, nil, nil, nil
	after, err := c.Serialize()
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("encoding reached live source: %v", err)
	}
}
