// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: MIT
package checkpoint

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/firmware"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/functionpeer"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/model"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/vsc"
	"github.com/NVIDIA/vmctl/pkg/device"
	"testing"
	"time"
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

func TestRepeatedResumeDoesNotRestartWorker(t *testing.T) {
	source := fixture(t)
	data, err := source.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	target := fixture(t)
	starts := 0
	target.StartWorker = func(bool) { starts++ }
	if err := target.Deserialize(data); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := target.Resume(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if starts != 1 {
		t.Fatalf("started worker %d times", starts)
	}
}

func TestCompositeRestoreRejectsBusyDestination(t *testing.T) {
	for _, component := range []string{"gateway", "firmware"} {
		t.Run(component, func(t *testing.T) {
			source, target := fixture(t), fixture(t)
			if err := source.Model.LoadFirmware("82.48.1886", "MT_0000001774", 0); err != nil {
				t.Fatal(err)
			}
			var busy func() bool
			cause := "checkpoint requires an idle VSC command mailbox"
			if component == "gateway" {
				g := target.Gateway
				g.AccessRegister = func(uint16, bool, []byte) byte { return vsc.RegisterPending }
				put := func(space, address, value uint32) {
					g.Write(12, 1, 4)
					g.Write(4, uint64(space), 4)
					g.Write(20, uint64(value), 4)
					g.Write(16, uint64(address|1<<31), 4)
				}
				put(10, 0, 11)
				mailbox := make([]byte, 36)
				binary.BigEndian.PutUint16(mailbox, 0x0804)
				binary.BigEndian.PutUint16(mailbox[4:], 0x506e)
				mailbox[6], mailbox[7] = 1, 1
				binary.BigEndian.PutUint16(mailbox[16:], 0x1805)
				for off := 0; off < len(mailbox); off += 4 {
					put(1, 0x100000+uint32(off), binary.BigEndian.Uint32(mailbox[off:]))
				}
				put(1, 0, 0x90010001)
				busy = func() bool { return g.CheckpointReady() != nil }
			} else {
				var err error
				source.Firmware, err = firmware.NewController([]uint32{4})
				if err != nil {
					t.Fatal(err)
				}
				target.Firmware, err = firmware.NewController([]uint32{4})
				if err != nil {
					t.Fatal(err)
				}
				target.Firmware.Replies <- firmware.Reply{Epoch: 1, Operation: firmware.Stage}
				busy = func() bool { return len(target.Firmware.Replies) == 1 }
				cause = "checkpoint requires an idle firmware update session"
			}
			if !busy() {
				t.Fatal("fixture not busy")
			}
			data, err := source.Serialize()
			if err != nil {
				t.Fatal(err)
			}
			err = target.Deserialize(data)
			want := "mlx5 native checkpoint failed\n  system error: " + cause
			if err == nil || err.Error() != want {
				t.Fatalf("got %v; want %s", err, want)
			}
			if target.Restored() || target.Model.RunningFirmwareLoaded() || !busy() {
				t.Fatal("rejection changed destination")
			}
		})
	}
}

func TestRejectedFreezeStillGatesGatewayClock(t *testing.T) {
	for _, reason := range []string{"canceled", "model busy"} {
		t.Run(reason, func(t *testing.T) {
			c := fixture(t)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if reason == "canceled" {
				cancel()
			} else {
				c.Model.BeginFirmwareReset()
			}
			if err := c.Freeze(ctx); err == nil {
				t.Fatal("fixture freeze succeeded")
			}
			captured := func() time.Time {
				data, err := c.Gateway.Serialize()
				if err != nil {
					t.Fatal(err)
				}
				var state struct{ CapturedAt time.Time }
				if err := json.Unmarshal(data, &state); err != nil {
					t.Fatal(err)
				}
				return state.CapturedAt
			}
			first, second := captured(), captured()
			if first.IsZero() || !first.Equal(second) {
				t.Fatal("failed freeze did not stop gateway clock")
			}
			if err := c.Resume(t.Context()); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestDirectSerializeResumesAfterAdmissionFailure(t *testing.T) {
	c := fixture(t)
	c.Model.BeginFirmwareReset()
	if _, err := c.Serialize(); err == nil {
		t.Fatal("expected busy model to reject serialization")
	}
	after := time.Now()
	data, err := c.Gateway.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	var state struct{ CapturedAt time.Time }
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatal(err)
	}
	if state.CapturedAt.Before(after) {
		t.Fatal("failed serialization left gateway clock frozen")
	}
}
