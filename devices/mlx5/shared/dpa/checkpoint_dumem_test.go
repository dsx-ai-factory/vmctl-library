// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: MIT

package dpa

import (
	"errors"
	"testing"
	"time"
)

func TestCheckpointDUMEMPreservesAccessChecksWhileFrozen(t *testing.T) {
	for _, name := range []string{"live", "foreign-owner", "missing", "heapless", "exited"} {
		t.Run(name, func(t *testing.T) {
			p, err := NewProcesses(1, 8, 65536, 65536)
			if err != nil {
				t.Fatal(err)
			}
			id, err := p.Create(7)
			if err != nil {
				t.Fatal(err)
			}
			if name != "heapless" {
				if err := p.BindHeap(7, id, 9, 0x10000, 65536, 12); err != nil {
					t.Fatal(err)
				}
			}
			if name == "exited" {
				if err := p.Map(7, id, 0x1000, 4, Readable|Executable, []byte{0x73, 0, 0, 0}); err != nil {
					t.Fatal(err)
				}
				thread := Thread{PC: 0x1000}
				thread.X[17] = 4 // flexio_dev_process_finish
				var exit *ProcessExit
				if err := p.Run(t.Context(), 7, id, &thread, 1); !errors.As(err, &exit) {
					t.Fatalf("exit process: %v", err)
				}
			}
			owner := uint16(7)
			if name == "foreign-owner" {
				owner = 8
			}
			if name == "missing" {
				id++
			}
			wantID, wantBase, wantSize, wantErr := p.DUMEM(owner, id)
			lease, err := p.Freeze(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			defer lease.Resume()
			type result struct {
				id         uint32
				base, size uint64
				err        error
			}
			done := make(chan result, 1)
			go func() {
				id, base, size, err := p.CheckpointDUMEM(owner, id)
				done <- result{id, base, size, err}
			}()
			select {
			case got := <-done:
				if got.id != wantID || got.base != wantBase || got.size != wantSize || !errors.Is(got.err, wantErr) {
					t.Fatalf("checkpoint lookup = %+v, want (%d, %d, %d, %v)", got, wantID, wantBase, wantSize, wantErr)
				}
			case <-time.After(time.Second):
				lease.Resume()
				select {
				case <-done:
				case <-time.After(time.Second):
					t.Fatal("inspection did not exit after releasing freeze lease")
				}
				t.Fatal("checkpoint heap inspection blocked on the frozen gate")
			}
		})
	}
}
