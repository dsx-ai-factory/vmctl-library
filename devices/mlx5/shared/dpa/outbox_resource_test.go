// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"context"
	"testing"
)

func TestOutboxConfigurationLifecycle(t *testing.T) {
	p, _ := NewProcesses(1, 8, 65536, 65536)
	id, _ := p.Create(7)
	p.Map(7, id, 0x1000, 4, Executable, []byte{0x73, 0, 0, 0})
	if err := p.BindUAR(8, id, 5); err != ErrPermission {
		t.Fatal(err)
	}
	if err := p.BindOutboxConfiguration(7, id, 3, 5); err != ErrPermission {
		t.Fatal(err)
	}
	if err := p.BindUAR(7, id, 5); err != nil {
		t.Fatal(err)
	}
	if err := p.BindOutboxConfiguration(7, id, 3, 5); err != nil {
		t.Fatal(err)
	}
	if err := p.UnbindUAR(7, id, 5); err != ErrBusy {
		t.Fatal(err)
	}
	state := Thread{PC: 0x1000}
	state.X[17] = 2
	state.X[10] = 3
	if err := p.Run(context.Background(), 7, id, &state, 1); err != nil || state.X[10] != 1 {
		t.Fatal(err)
	}
	old := state.outbox.generation
	if err := p.UnbindOutboxConfiguration(8, id, 3); err != ErrPermission {
		t.Fatal(err)
	}
	if err := p.UnbindOutboxConfiguration(7, id, 3); err != nil {
		t.Fatal(err)
	}
	if err := p.BindOutboxConfiguration(7, id, 3, 5); err != nil {
		t.Fatal(err)
	}
	if p.entries[id].outboxes[3].generation == old {
		t.Fatal("generation reused")
	}
	// UAR/device extension authorization alone cannot revive a stale config.
	p.BindUARExtension(7, id, 0, 0)
	state.PC = 0x1000
	state.X[17] = 5
	state.X[10] = 0
	state.X[11] = 0
	if err := p.Run(context.Background(), 7, id, &state, 1); err != nil {
		t.Fatal(err)
	}
	memory := processMemory{p.entries[id].memory, p, id, &state}
	if _, err := memory.backend(); err != ErrPermission {
		t.Fatal(err)
	}
	p.UnbindOutboxConfiguration(7, id, 3)
	if err := p.UnbindUAR(7, id, 5); err != nil {
		t.Fatal(err)
	}
	state.PC = 0x1000
	state.X[17] = 2
	state.X[10] = 3
	if err := p.Run(context.Background(), 7, id, &state, 1); err != nil || state.X[10] != 0 {
		t.Fatal(err)
	}
}

func TestDefaultOutboxPrimarySelectionRevocation(t *testing.T) {
	p, _ := NewProcesses(1, 8, 65536, 65536)
	defer p.Reset()
	id, _ := p.Create(7)
	// ld a2,0(a1), as emitted by the public PCC startup message stream.
	if err := p.Map(7, id, 0x1000, 4, Executable, []byte{3, 182, 5, 0}); err != nil {
		t.Fatal(err)
	}
	for _, err := range []error{p.BindUAR(7, id, 5), p.BindOutboxConfiguration(7, id, 3, 5), p.BindUARExtension(7, id, 0, 99), p.AttachConfiguredOutbox(7, id, 3, 0, &recordingOutbox{busy: true}), p.SetDefaultOutbox(7, id, 3)} {
		if err != nil {
			t.Fatal(err)
		}
	}
	state := Thread{PC: 0x1000}
	state.X[11] = outboxBase
	if err := p.Run(context.Background(), 7, id, &state, 1); err != nil || state.X[12] != 1 || !state.HasSelectedUAR || state.SelectedUAR != 0 {
		t.Fatal(err, state.X[12])
	}
	if _, err := p.SelectedUARExtension(8, id, &state); err != ErrPermission {
		t.Fatal(err)
	}
	if err := p.UnbindUARExtension(7, id, 0); err != nil {
		t.Fatal(err)
	}
	if err := p.BindUARExtension(7, id, 0, 99); err != nil {
		t.Fatal(err)
	}
	state.PC = 0x1000
	if err := p.Run(context.Background(), 7, id, &state, 1); err == nil {
		t.Fatal("revoked primary selection revived")
	}
	// A process with a default configuration but no matching backend cannot
	// acquire access merely by starting another thread.
	fresh := Thread{PC: 0x1000}
	fresh.X[11] = outboxBase
	if err := p.Run(context.Background(), 7, id, &fresh, 1); err == nil {
		t.Fatal("stale backend admitted")
	}
}
