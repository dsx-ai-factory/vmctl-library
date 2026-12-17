// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"context"
	"fmt"
	"sync"
)

// processMutex gates ordinary operations independently of checkpoint inspection.
// Checkpoint code takes data only; it never recursively takes gate.
type processMutex struct {
	lifecycle sync.Mutex
	gate      sync.RWMutex
	data      sync.Mutex
	frozen    bool
}

func (m *processMutex) Lock()   { m.gate.RLock(); m.data.Lock() }
func (m *processMutex) Unlock() { m.data.Unlock(); m.gate.RUnlock() }

// FrozenProcesses owns a pause of all process operations. Call Resume before
// cleanup. Callers must also stop direct mutations of exported Thread fields.
// Checkpoint inspection remains available while ordinary operations wait.
type FrozenProcesses struct {
	processes *Processes
	once      sync.Once
}

// Freeze waits for the current bounded execution slice and all admitted process
// operations to finish. Lifecycle callers must not acquire a second lease until
// the first is resumed. Context cancellation is checked before and after draining.
func (p *Processes) Freeze(ctx context.Context) (*FrozenProcesses, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if p == nil {
		return &FrozenProcesses{}, nil
	}
	if !p.mu.lifecycle.TryLock() {
		return nil, fmt.Errorf("DPA processes already frozen or freezing")
	}
	p.mu.gate.Lock()
	if err := ctx.Err(); err != nil {
		p.mu.gate.Unlock()
		p.mu.lifecycle.Unlock()
		return nil, err
	}
	p.mu.data.Lock()
	p.mu.frozen = true
	p.mu.data.Unlock()
	return &FrozenProcesses{processes: p}, nil
}

// Resume releases a pause exactly once, including an aborted capture.
func (f *FrozenProcesses) Resume() {
	if f == nil {
		return
	}
	f.once.Do(func() {
		if p := f.processes; p != nil {
			p.mu.data.Lock()
			p.mu.frozen = false
			p.mu.data.Unlock()
			p.mu.gate.Unlock()
			p.mu.lifecycle.Unlock()
		}
	})
}
