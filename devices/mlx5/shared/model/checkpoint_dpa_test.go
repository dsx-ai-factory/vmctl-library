// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: MIT
package model

import (
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"testing"
)

func TestCheckpointAllocatedDPAProcessMemory(t *testing.T) {
	m, mem := newTestModel(t)
	m.userContexts[7] = true
	p, err := dpa.NewProcesses(8, 256, 64<<20, 512<<20)
	if err != nil {
		t.Fatal(err)
	}
	handle, err := p.Create(7)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Map(7, handle, 0x10000, 4096, dpa.Readable|dpa.Writable, []byte("retained DPA heap")); err != nil {
		t.Fatal(err)
	}
	m.dpaProcesses = p
	m.dpaProcessIDs = map[uint32]dpa.Handle{1: handle}
	m.nextDPAProcessID = 1
	restored, _, _ := checkpointRDMARoundTrip(t, m, mem)
	var data [17]byte
	if err := restored.dpaProcesses.Read(7, handle, 0x10000, data[:]); err != nil {
		t.Fatal(err)
	}
	if string(data[:]) != "retained DPA heap" {
		t.Fatalf("lost DPA memory: %q", data)
	}
}
