// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"reflect"
	"testing"

	"github.com/NVIDIA/vmctl/devices/mlx5/shared/checkpointdata"
)

func TestCheckpointEnvelopeIsPureData(t *testing.T) {
	if err := checkpointdata.CheckType(reflect.TypeFor[modelCheckpoint]()); err != nil {
		t.Fatal(err)
	}
}

func TestCapturedConfigurationOutlivesSource(t *testing.T) {
	m := checkpointStagedPCCFixture(t)
	if err := m.Freeze(t.Context()); err != nil {
		t.Fatal(err)
	}
	captured, err := m.CaptureConfiguration(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	before, err := captured.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Resume(t.Context()); err != nil {
		t.Fatal(err)
	}
	id := m.dpaProcessIDs[1]
	if err := m.dpaProcesses.Write(1, id, 0x2000, []byte("changed source DPA memory")); err != nil {
		t.Fatal(err)
	}
	m.queue = 999
	m.pccConfigs[1].request.CQs[0] = 999
	m.Close()
	after, err := captured.Serialize()
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("encoding depended on changed/destroyed source: %v", err)
	}
}
