// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: MIT

package model

import (
	"context"
	"encoding/json"
	"runtime"
	"testing"
	"time"

	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
)

// This fixture needs no external SDK ELF: checkpointing an admitted, staged PCC
// configuration must work before any worker executes or network traffic flows.
func checkpointStagedPCCFixture(t *testing.T) *Model {
	t.Helper()
	m, _ := newTestModel(t)
	const owner = 1
	m.userContexts[owner] = true
	p, err := dpa.NewProcesses(1, 8, 1<<20, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	id, err := p.Create(owner)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.BindHeap(owner, id, 1, 0x100000, 65536, 12); err != nil {
		t.Fatal(err)
	}
	if err := p.Map(owner, id, 0x1000, 4, dpa.Executable, []byte{0x73, 0, 0, 0}); err != nil {
		t.Fatal(err)
	}
	if err := p.Map(owner, id, 0x2000, 72, dpa.Readable|dpa.Writable, nil); err != nil {
		t.Fatal(err)
	}
	thread, err := p.CreateThread(owner, id, dpa.ThreadCreate{Owner: owner, Process: 1, Entry: 0x1000, Context: 0x2000}, 0x3000, 65536, 4096, 1)
	if err != nil {
		t.Fatal(err)
	}
	dumem, _, _, err := p.DUMEM(owner, id)
	if err != nil {
		t.Fatal(err)
	}
	m.dpaProcesses = p
	m.dpaProcessIDs = map[uint32]dpa.Handle{1: id}
	m.nextDPAProcessID = 1
	m.dpaThreads = map[uint32]dpaThreadResource{1: {owner: owner, process: id, state: thread}}
	m.nextDPAThreadID = 1
	m.dpaUARs = map[uint32]dpaOutboxResource{1: {owner: owner, process: id}}
	m.nextDPAUARID = 1
	host := &rdmaQP{state: 3, dpaOwner: owner, hostRingUMEM: 1, hostEndpoint: true, localPeer: 2}
	host.context[172], host.context[10] = 3, 0x80
	device := &rdmaQP{state: 3, dpaOwner: owner, dpaDUMEM: dumem, localRQ: &dmaRing{}, localPeer: 1, dpaUAR: 1, dpaSendCQ: 1, dpaReceiveCQ: 1}
	m.rdmaQPs = map[uint32]*rdmaQP{1: host, 2: device}
	m.cqs = map[uint32]*completionQueue{1: {owner: owner, dumem: dumem, dpaThread: 1, dpaUAR: 1, ring: dmaRing{LogStride: 6}}}
	request := dpa.PCCCreate{Owner: owner, CommandQP: 1, CQs: []uint32{1}}
	resources, err := m.resolvePCCResources(request)
	if err != nil {
		t.Fatalf("admit PCC resource graph: %v", err)
	}
	m.pccConfigs = map[uint32]*pccConfigResource{1: {owner: owner, request: request, resources: resources}}
	m.nextPCCConfigID = 1
	if err := m.CheckpointReady(); err != nil {
		t.Fatalf("fixture is not checkpoint-ready before freeze: %v", err)
	}
	return m
}

func TestCheckpointConfigurationSerializesFrozenPCC(t *testing.T) {
	for _, withPCC := range []bool{false, true} {
		name := "without-PCC"
		if withPCC {
			name = "with-PCC"
		}
		t.Run(name, func(t *testing.T) {
			m := checkpointStagedPCCFixture(t)
			if !withPCC {
				m.pccConfigs = nil
			}
			if err := m.Freeze(t.Context()); err != nil {
				t.Fatalf("freeze: %v", err)
			}
			t.Log("Freeze completed; serializing configuration")
			t.Cleanup(func() {
				if err := m.Resume(context.WithoutCancel(t.Context())); err != nil {
					t.Errorf("resume: %v", err)
				}
				m.stopCheckpointTimers()
			})
			type result struct {
				data json.RawMessage
				err  error
			}
			done := make(chan result, 1)
			go func() {
				data, err := m.SerializeConfiguration()
				done <- result{data, err}
			}()
			select {
			case r := <-done:
				if r.err != nil || !json.Valid(r.data) {
					t.Fatalf("serialize frozen configuration: %v", r.err)
				}
			case <-time.After(2 * time.Second):
				stack := make([]byte, 64<<10)
				n := runtime.Stack(stack, true)
				// Release only the process gate, then join before model cleanup.
				// This permits the test to fail without leaking its blocked goroutine.
				m.checkpointDPA.Resume()
				select {
				case <-done:
				case <-time.After(2 * time.Second):
					t.Fatal("serializer did not exit after releasing the DPA freeze lease")
				}
				t.Fatalf("SerializeConfiguration blocked after successful Freeze:\n%s", stack[:n])
			}
		})
	}
}
