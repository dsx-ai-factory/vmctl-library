// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package model

import (
	"fmt"
	"sync"
)

// Health values of the health register (FAULT.md).
const (
	HealthOK     uint32 = 0
	HealthFailed uint32 = 1
)

// FaultMarker names the file in the tray's device storage whose presence
// fails the GPU at index (FAULT.md). The device watches this name and the
// tray tool creates and removes it.
func FaultMarker(index uint32) string { return fmt.Sprintf("fault-gpu%d", index) }

// Health holds one GPU's injected fault state and counts its changes, so the
// guest driver can notice them by polling the generation. A GPU is healthy
// until a fault is injected.
type Health struct {
	mu         sync.Mutex
	failed     bool
	generation uint32
}

// NewHealth returns the health of a GPU without a fault.
func NewHealth() *Health { return &Health{} }

// Set records whether the GPU is failed and reports whether that changed.
func (h *Health) Set(failed bool) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if failed == h.failed {
		return false
	}
	h.failed = failed
	h.generation++
	return true
}

// Snapshot is the current health register value and its generation.
func (h *Health) Snapshot() (uint32, uint32) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.failed {
		return HealthFailed, h.generation
	}
	return HealthOK, h.generation
}
