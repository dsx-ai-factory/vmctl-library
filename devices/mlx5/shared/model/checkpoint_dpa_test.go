// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/json"
	"errors"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/checkpointjson"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"testing"
	"time"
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

// A valid 49 MiB address space expands beyond the old 64 MiB JSON node limit.
func TestCheckpointLargeDPASpaceRoundTrip(t *testing.T) {
	m, mem := newTestModel(t)
	m.userContexts[7] = true
	p, err := dpa.NewProcesses(1, 2, 64<<20, 64<<20)
	if err != nil {
		t.Fatal(err)
	}
	id, err := p.Create(7)
	if err != nil {
		t.Fatal(err)
	}
	const size = 49 << 20
	if err := p.Map(7, id, 0x1000, size, dpa.Readable|dpa.Writable, []byte{42}); err != nil {
		t.Fatal(err)
	}
	if err := p.Write(7, id, 0x1000+size-1, []byte{43}); err != nil {
		t.Fatal(err)
	}
	m.dpaProcesses = p
	m.dpaProcessIDs = map[uint32]dpa.Handle{1: id}
	m.nextDPAProcessID = 1
	target, _, _ := checkpointRDMARoundTrip(t, m, mem)
	for address, want := range map[uint64]byte{0x1000: 42, 0x1000 + size - 1: 43} {
		var got [1]byte
		if err := target.dpaProcesses.Read(7, id, address, got[:]); err != nil || got[0] != want {
			t.Fatal(address, got, err)
		}
	}
}

func TestCheckpointGraphPayloadBound(t *testing.T) {
	nodes := make([]checkpointNode, 1)
	total := checkpointjson.ExpandedLimit - 1
	err := recordCapturedNode(nodes, &total, 1, json.RawMessage(`{}`))
	if err == nil || err.Error() != "checkpoint graph exceeds 268435456 bytes" {
		t.Fatalf("unexpected error: %v", err)
	}
	if nodes[0].Data != nil || total != checkpointjson.ExpandedLimit-1 {
		t.Fatal("over-limit node published")
	}
}

func TestCheckpointFrozenDPACloseAndReplacement(t *testing.T) {
	m, _ := newTestModel(t)
	m.userContexts[7] = true
	p, err := dpa.NewProcesses(1, 2, 4096, 4096)
	if err != nil {
		t.Fatal(err)
	}
	id, err := p.Create(7)
	if err != nil {
		t.Fatal(err)
	}
	m.dpaProcesses = p
	m.dpaProcessIDs = map[uint32]dpa.Handle{1: id}
	m.nextDPAProcessID = 1
	if err := m.Freeze(t.Context()); err != nil {
		t.Fatal(err)
	}
	data, err := m.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Deserialize(data); err != nil {
		t.Fatal(err)
	}
	// Replacement releases the old manager's lease, and Close releases the new.
	if _, err := p.Create(7); !errors.Is(err, dpa.ErrLimit) {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { m.Close(); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Close deadlocked with a frozen DPA")
	}
}

func TestCheckpointDPANilQueueRejectedAtomically(t *testing.T) {
	m, _ := newTestModel(t)
	p, err := dpa.NewProcesses(1, 1, 4096, 4096)
	if err != nil {
		t.Fatal(err)
	}
	m.dpaProcesses = p
	data, err := m.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	m.rdmaQPs[1] = nil
	if err := m.CheckpointReady(); err == nil {
		t.Fatal("nil queue accepted at capture")
	}
	var state modelCheckpoint
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(state.Graph.Nodes[state.Graph.Root-1].Data, &fields); err != nil {
		t.Fatal(err)
	}
	fields["rdmaQPs"] = json.RawMessage(`[{"Key":1,"Value":0}]`)
	state.Graph.Nodes[state.Graph.Root-1].Data, err = json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	bad, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	target, mem := newTestModel(t)
	target.queue = 42
	if err := target.Deserialize(bad); err == nil {
		t.Fatal("nil queue accepted at restore")
	}
	if target.queue != 42 || target.memory != mem || target.dpaProcesses != nil {
		t.Fatal("failed restore changed destination")
	}
}

func TestCaptureEnforcesCumulativeGraphBudget(t *testing.T) {
	g := &checkpointEncoder{ids: map[any]int{}, capturedBytes: checkpointjson.ExpandedLimit - 3}
	var first, second int
	save := func(key *int) (int, error) {
		return g.SaveDataNode("test", key, func() (any, error) { return "a", nil })
	}
	id, err := save(&first)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := save(&second); err == nil {
		t.Fatal("capture accepted a second node beyond the graph budget")
	}
	if len(g.data) != 1 || g.capturedBytes != checkpointjson.ExpandedLimit {
		t.Fatal("capture retained the over-budget node or charged the wrong size")
	}
	if _, ok := g.data[id]; !ok {
		t.Fatal("capture lost the in-budget node")
	}
}
