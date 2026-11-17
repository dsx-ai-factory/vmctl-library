// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: MIT
package checkpoint

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/functionpeer"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/model"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/vsc"
	"github.com/NVIDIA/vmctl/pkg/device"
	"testing"
)

type memory struct{}

func (memory) Read(uint64, []byte) error  { return nil }
func (memory) Write(uint64, []byte) error { return nil }
func fixture(t *testing.T) *NIC {
	t.Helper()
	m, err := model.NewConnectX9(memory{})
	if err != nil {
		t.Fatal(err)
	}
	return &NIC{Model: m, Gateway: vsc.New(0x224)}
}
func TestCompositeRestoreRejectsInvalidComponentBeforePublishingModel(t *testing.T) {
	c := fixture(t)
	if err := c.Model.LoadFirmware("82.48.1886", "MT_0000001774", 0); err != nil {
		t.Fatal(err)
	}
	data, err := c.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	var saved state
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	saved.Gateway = json.RawMessage(`{"Chip":42}`)
	data, err = json.Marshal(saved)
	if err != nil {
		t.Fatal(err)
	}
	target := fixture(t)
	if err := target.Deserialize(data); err == nil {
		t.Fatal("accepted a foreign VSC")
	}
	if target.Restored() || target.Model.RunningFirmwareLoaded() {
		t.Fatal("failed composite restore published model state")
	}
}
func TestFreezeFailureResumesStoppedWorkerWithoutColdFirmwareLatch(t *testing.T) {
	c := fixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	stops, starts := 0, 0
	c.StopWorker = func() { stops++; cancel() }
	c.StartWorker = func(resume bool) {
		if !resume {
			t.Fatal("recovery requested a cold firmware latch")
		}
		starts++
	}
	if err := c.Freeze(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
	if stops != 1 {
		t.Fatal("worker not joined")
	}
	if err := c.Resume(t.Context()); err != nil {
		t.Fatal(err)
	}
	if starts != 1 {
		t.Fatal("failed freeze did not restart worker")
	}
}
func TestFreezeSerializeRestoreAndResumeWorkerLifecycle(t *testing.T) {
	c := fixture(t)
	joined := false
	c.StopWorker = func() { joined = true }
	if err := c.Freeze(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !joined {
		t.Fatal("capture did not join worker")
	}
	data, err := c.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	target := fixture(t)
	starts := 0
	target.StartWorker = func(resume bool) {
		if !resume {
			t.Fatal("restore requested cold firmware latch")
		}
		starts++
	}
	if err := target.Deserialize(data); err != nil {
		t.Fatal(err)
	}
	if starts != 0 {
		t.Fatal("deserialize started worker before stack resume")
	}
	if err := target.Resume(t.Context()); err != nil {
		t.Fatal(err)
	}
	if starts != 1 || !target.Restored() {
		t.Fatal("resume did not restart restored worker")
	}
}

type disconnectedPeers struct{}

func (disconnectedPeers) List() []device.PeerInfo { return nil }
func (disconnectedPeers) TrySend(device.PeerID, []byte) device.SendResult {
	return device.SendDisconnected
}
func (disconnectedPeers) TryReceive() (device.Message, bool) { return device.Message{}, false }

func TestSourceCaptureResumeKeepsExistingPeerSessions(t *testing.T) {
	c := fixture(t)
	control, err := functionpeer.NewConnectX9Plane(disconnectedPeers{}, true, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := control.EnableMultiportPeer(1, func([]byte) {}); err != nil {
		t.Fatal(err)
	}
	c.Control = control
	// This attachment was restored earlier, then continued running normally.
	c.restored = true
	before, err := control.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Freeze(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Serialize(); err != nil {
		t.Fatal(err)
	}
	if err := c.Resume(t.Context()); err != nil {
		t.Fatal(err)
	}
	after, err := control.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("source resume restarted its existing multiport session")
	}
}
