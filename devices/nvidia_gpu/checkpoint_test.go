// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: MIT
package main

import (
	"bytes"
	"encoding/json"
	"github.com/NVIDIA/vmctl/devices/nvidia_gpu/model"
	"testing"
)

func TestFrozenGPUEncodingDoesNotReachFabric(t *testing.T) {
	c := &gpuCheckpoint{link: newFabricLink(model.NewFabric(), linkGUID)}
	if err := c.Freeze(t.Context()); err != nil {
		t.Fatal(err)
	}
	before, err := c.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	c.link = nil
	after, err := c.Serialize()
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("encoding reached live GPU: %v", err)
	}
}

func TestCheckpointRestoresBlankGPUAndRetainsSourceOnResume(t *testing.T) {
	source := newFabricLink(model.NewFabric(), linkGUID)
	programmed := model.FabricInfo{State: model.FabricCompleted, CliqueID: 32766, ClusterUUID: [16]byte{0x11}}
	source.fabric.Apply(programmed)
	stops, starts := 0, 0
	c := &gpuCheckpoint{link: source, stop: func() { stops++ }, start: func() { starts++ }}
	if err := c.Freeze(t.Context()); err != nil {
		t.Fatal(err)
	}
	data, err := c.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	var policy gpuCheckpointState
	if err := json.Unmarshal(data, &policy); err != nil {
		t.Fatal(err)
	}
	if policy.Policy != "reset-to-blank" {
		t.Fatal("reset policy missing from checkpoint")
	}
	if err := c.Resume(t.Context()); err != nil {
		t.Fatal(err)
	}
	if info, _ := source.fabric.Snapshot(); info != programmed || !source.fabric.Received() {
		t.Fatal("capture/resume changed source GPU")
	}
	if stops != 1 || starts != 1 {
		t.Fatal("hello worker lifecycle incorrect")
	}
	target := newFabricLink(model.NewFabric(), linkGUID)
	target.fabric.Apply(programmed)
	restore := &gpuCheckpoint{link: target}
	if err := restore.Deserialize(data); err != nil {
		t.Fatal(err)
	}
	if info, generation := target.fabric.Snapshot(); info != model.Detached || generation != 0 || target.fabric.Received() {
		t.Fatal("GPU did not restore blank")
	}
	if target.guid != linkGUID || target.mac != model.LinkMAC(linkGUID) || !target.helloDue.Load() {
		t.Fatal("identity or discovery state lost")
	}
	// The same register object must immediately reflect the blank fabric.
	tray, err := model.ParseTray(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	registers, err := model.NewRegisters(tray, 0, target.fabric)
	if err != nil {
		t.Fatal(err)
	}
	if registers.Read(model.RegFabricState, 4) != uint64(model.FabricNotStarted) || registers.Read(model.RegCliqueID, 4) != 0 {
		t.Fatal("registers retained old fabric state")
	}
}
func TestCheckpointRejectsAnotherGPUWithoutBlankingState(t *testing.T) {
	target := newFabricLink(model.NewFabric(), linkGUID)
	programmed := model.FabricInfo{State: model.FabricCompleted, CliqueID: 9}
	target.fabric.Apply(programmed)
	c := &gpuCheckpoint{link: target}
	data, err := json.Marshal(gpuCheckpointState{1, "reset-to-blank", linkGUID + 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Deserialize(data); err == nil {
		t.Fatal("accepted another GPU identity")
	}
	if info, _ := target.fabric.Snapshot(); info != programmed {
		t.Fatal("invalid checkpoint blanked target")
	}
}
