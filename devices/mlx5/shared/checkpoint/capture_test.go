// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: MIT
package checkpoint

import (
	"bytes"
	"testing"
)

func TestFrozenNICSerializationCannotReachLiveComponents(t *testing.T) {
	c := fixture(t)
	if err := c.Freeze(t.Context()); err != nil {
		t.Fatal(err)
	}
	before, err := c.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	c.Model.Close()
	c.Model, c.Gateway, c.Control, c.Firmware = nil, nil, nil, nil
	c.StopWorker = func() { panic("serialization reached worker") }
	c.StartWorker = func(bool) { panic("serialization reached worker") }
	after, err := c.Serialize()
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("frozen encoding reached live source: %v", err)
	}
}
