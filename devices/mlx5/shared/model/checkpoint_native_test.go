// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model_test

import (
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/checkpoint"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/model"
	"testing"
)

func TestNativeCheckpointFailsOutstandingRDMAWithoutReplay(t *testing.T) {
	source, target, check := model.NativeRDMACheckpointFixture(t)
	capture, restore := &checkpoint.NIC{Model: source}, &checkpoint.NIC{Model: target}
	if err := capture.Freeze(t.Context()); err != nil {
		t.Fatal(err)
	}
	data, err := capture.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	if err := restore.Deserialize(data); err != nil {
		t.Fatal(err)
	}
	if err := capture.Resume(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := restore.Resume(t.Context()); err != nil {
		t.Fatal(err)
	}
	check()
}
