// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package dpa

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestFreezeGatesExecutionAndMutationButAllowsInspection(t *testing.T) {
	p := processes(t)
	id, err := p.Create(1)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Map(1, id, 0, 4, Readable|Executable, []byte{0x6f, 0, 0, 0}); err != nil {
		t.Fatal(err)
	}
	if err := p.Map(1, id, 16, 4, Readable|Writable, nil); err != nil {
		t.Fatal(err)
	}
	lease, err := p.Freeze(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Resume()
	if _, err := p.Freeze(t.Context()); err == nil {
		t.Fatal("duplicate freeze accepted")
	}
	run := make(chan error, 1)
	write := make(chan error, 1)
	thread := Thread{}
	go func() { run <- p.Run(context.Background(), 1, id, &thread, 10) }()
	go func() { write <- p.Write(1, id, 16, []byte{42}) }()
	// Inspection must progress even when ordinary operations are queued.
	if owner, err := p.CheckpointOwner(id); err != nil || owner != 1 {
		t.Fatal(owner, err)
	}
	select {
	case err := <-run:
		t.Fatalf("Run completed while frozen: %v", err)
	case err := <-write:
		t.Fatalf("Write completed while frozen: %v", err)
	case <-time.After(20 * time.Millisecond):
	}
	lease.Resume()
	lease.Resume()
	for _, done := range []chan error{run, write} {
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(time.Second):
			t.Fatal("operation did not resume")
		}
	}
	if thread.Retired != 10 {
		t.Fatal(thread.Retired)
	}
	var value [1]byte
	if err := p.Read(1, id, 16, value[:]); err != nil || value[0] != 42 {
		t.Fatal(value, err)
	}
}

func TestCanceledFreezeLeavesProcessesUsable(t *testing.T) {
	p := processes(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := p.Freeze(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := p.Create(1); err != nil {
		t.Fatal(err)
	}
	lease, err := p.Freeze(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	lease.Resume()
}

func TestCheckpointEncodingRequiresFreeze(t *testing.T) {
	p := processes(t)
	// No graph methods are reached when the freeze precondition fails.
	if _, err := EncodeCheckpointProcesses(nil, p); err == nil {
		t.Fatal("unfrozen encoding accepted")
	}
}
