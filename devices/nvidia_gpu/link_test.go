// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"

	"github.com/nvidia-dev/vmctl/devices/nvidia_gpu/model"
	"github.com/nvidia-dev/vmctl/pkg/device"
)

type fakeUplink struct {
	received    [][]byte
	transmitted [][]byte
	full        bool
	errors      chan error
}

func (u *fakeUplink) TryTransmit(frame []byte) bool {
	if u.full {
		return false
	}
	u.transmitted = append(u.transmitted, append([]byte(nil), frame...))
	return true
}

func (u *fakeUplink) TryReceive() ([]byte, bool) {
	if len(u.received) == 0 {
		return nil, false
	}
	frame := u.received[0]
	u.received = u.received[1:]
	return frame, true
}

func (u *fakeUplink) Errors() <-chan error { return u.errors }
func (u *fakeUplink) Reset()               {}

type fakeVMD struct {
	device.VMD
	uplink device.PacketNetwork
}

func (v fakeVMD) Network(device.Notifier) (device.PacketNetwork, error) { return v.uplink, nil }

type countingNotifier struct{ count int }

func (n *countingNotifier) Notify() { n.count++ }

const linkGUID uint64 = 0x0a00000000000001

func switchState(guid uint64, clique uint32) []byte {
	frame := make([]byte, 60)
	copy(frame[0:6], bytes.Repeat([]byte{0xff}, 6))
	frame[12], frame[13] = 0x88, 0xb5
	copy(frame[14:], "NVFB\x01\x02\x00\x00")
	binary.BigEndian.PutUint64(frame[22:30], guid)
	frame[34] = model.FabricCompleted
	binary.BigEndian.PutUint32(frame[38:42], clique)
	frame[42] = 0x11 // first byte of the cluster UUID
	return frame
}

func attached(t *testing.T) (*fabricLink, *fakeUplink, *countingNotifier, func()) {
	t.Helper()
	uplink := &fakeUplink{errors: make(chan error, 1)}
	notifier := &countingNotifier{}
	link := newFabricLink(model.NewFabric(), linkGUID)
	cancel, finished, err := link.attach(fakeVMD{uplink: uplink}, notifier)
	if err != nil {
		t.Fatal(err)
	}
	return link, uplink, notifier, func() { cancel(); <-finished }
}

func TestLinkSaysHelloAndAppliesItsState(t *testing.T) {
	link, uplink, notifier, stop := attached(t)
	defer stop()
	if notifier.count == 0 {
		t.Fatal("attach did not request an event to send the first hello")
	}
	if err := link.handle(); err != nil {
		t.Fatal(err)
	}
	if len(uplink.transmitted) != 1 || !bytes.Equal(uplink.transmitted[0], model.HelloFrame(model.LinkMAC(linkGUID), linkGUID)) {
		t.Fatalf("transmitted %x, want one hello", uplink.transmitted)
	}
	uplink.received = append(uplink.received, switchState(linkGUID+1, 9), switchState(linkGUID, 32766))
	if err := link.handle(); err != nil {
		t.Fatal(err)
	}
	info, generation := link.fabric.Snapshot()
	if info.State != model.FabricCompleted || info.CliqueID != 32766 || info.ClusterUUID[0] != 0x11 || generation != 1 {
		t.Fatalf("fabric = %+v generation %d; the other GPU's state must be ignored", info, generation)
	}
	if link.ignored != 1 {
		t.Fatalf("ignored %d frames, want 1", link.ignored)
	}
	if len(uplink.transmitted) != 1 {
		t.Fatal("a GPU that has its state sent another hello")
	}
}

func TestLinkRetriesAHelloTheUplinkRefused(t *testing.T) {
	link, uplink, _, stop := attached(t)
	defer stop()
	uplink.full = true
	if err := link.handle(); err != nil {
		t.Fatal(err)
	}
	uplink.full = false
	if err := link.handle(); err != nil {
		t.Fatal(err)
	}
	if len(uplink.transmitted) != 1 {
		t.Fatalf("transmitted %d hellos after backpressure, want 1", len(uplink.transmitted))
	}
}

func TestResetGPUAsksAgain(t *testing.T) {
	link, uplink, _, stop := attached(t)
	defer stop()
	uplink.received = append(uplink.received, switchState(linkGUID, 1))
	if err := link.handle(); err != nil {
		t.Fatal(err)
	}
	link.reset()
	if link.fabric.Received() {
		t.Fatal("reset did not forget the switch's state")
	}
	if err := link.handle(); err != nil {
		t.Fatal(err)
	}
	if len(uplink.transmitted) != 2 {
		t.Fatalf("transmitted %d hellos, want 2: at attach and after reset", len(uplink.transmitted))
	}
	if info, _ := link.fabric.Snapshot(); info.CliqueID != 1 {
		t.Fatal("reset cleared the fabric state; the switch's answer replaces it")
	}
}

func TestTerminalUplinkErrorStopsDispatch(t *testing.T) {
	link, uplink, _, stop := attached(t)
	defer stop()
	failed := errors.New("uplink closed")
	uplink.errors <- failed
	if err := link.handle(); !errors.Is(err, failed) {
		t.Fatalf("handle() = %v, want %v", err, failed)
	}
}

func TestUnboundUplinkLeavesTheGPUDetached(t *testing.T) {
	link := newFabricLink(model.NewFabric(), linkGUID)
	cancel, finished, err := link.attach(fakeVMD{}, &countingNotifier{})
	if err != nil || cancel != nil || finished != nil {
		t.Fatalf("attach() = %v, %v, %v; want no worker and no error", cancel != nil, finished != nil, err)
	}
	if err := link.handle(); err != nil {
		t.Fatal(err)
	}
	if info, _ := link.fabric.Snapshot(); info != model.Detached {
		t.Fatalf("fabric = %+v, want detached", info)
	}
}
