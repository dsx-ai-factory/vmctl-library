// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"encoding/json"
	"testing"

	"github.com/NVIDIA/vmctl/devices/mlx5/shared/mpesw"
)

func TestCheckpointRejectsBusyFirmwareEnvelopeAtomically(t *testing.T) {
	m, mem := newTestModel(t)
	data, err := m.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	var state modelCheckpoint
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatal(err)
	}
	state.FirmwareStatus |= 1
	data, err = json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	target := checkpointTarget(t, m, mem)
	target.queue = 1234
	err = target.Deserialize(data)
	want := "mlx5 checkpoint state is invalid\n  system error: checkpoint requires a completed firmware reset"
	if err == nil || err.Error() != want {
		t.Fatalf("got %v; want %s", err, want)
	}
	if target.queue != 1234 || target.firmwareStatus.Load() != 0 {
		t.Fatal("invalid envelope changed destination")
	}
}

func TestCheckpointRejectsActiveMultiport(t *testing.T) {
	for _, mode := range []string{"root", "forward"} {
		t.Run(mode, func(t *testing.T) {
			m, _ := newTestModel(t)
			if mode == "root" {
				m.remoteRoot = 1
			} else {
				m.multiportForward = &multiportForwarding{enabled: true}
			}
			want := "mlx5 checkpoint state is invalid\n  system error: checkpoint does not support active multiport configurations"
			err := m.Freeze(t.Context())
			if err == nil || err.Error() != want {
				t.Fatalf("got %v; want %s", err, want)
			}
			if _, err := m.SerializeConfiguration(); err == nil {
				t.Fatal("accepted active multiport")
			}
		})
	}
}

func TestCheckpointEncoderEnforcesGraphBound(t *testing.T) {
	m, _ := newTestModel(t)
	g := &checkpointEncoder{ids: map[any]int{}, nodes: make([]checkpointNode, checkpointGraphNodeLimit)}
	_, err := saveModel(g, m)
	if err == nil || err.Error() != "checkpoint graph exceeds 1048576 nodes" {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(g.nodes) != checkpointGraphNodeLimit {
		t.Fatal("encoder grew beyond the bound")
	}
}

type checkpointMultiportBackend struct{}

func (checkpointMultiportBackend) Ready() bool        { return true }
func (checkpointMultiportBackend) Activate(bool) byte { return 0 }
func (checkpointMultiportBackend) Deactivate() byte   { return 0 }
func (checkpointMultiportBackend) Reset()             {}

func TestCheckpointRejectsActiveDestinationAtomically(t *testing.T) {
	m, mem := newTestModel(t)
	data, err := m.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	target := checkpointTarget(t, m, mem)
	target.multiport = mpesw.New(checkpointMultiportBackend{})
	request := make([]byte, 16)
	binary.BigEndian.PutUint16(request, mpesw.Create)
	request[10] = 2
	if status := target.multiport.Command(mpesw.Create, request, make([]byte, 16)); status != 0 {
		t.Fatalf("fixture activation failed: %d", status)
	}
	target.queue = 1234
	err = target.Deserialize(data)
	want := "mlx5 checkpoint state is invalid\n  system error: checkpoint does not support active multiport configurations"
	if err == nil || err.Error() != want {
		t.Fatalf("got %v; want %s", err, want)
	}
	if target.queue != 1234 || target.multiport.CheckpointReady() == nil {
		t.Fatal("failed restore changed active target")
	}
}
