//go:build !connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package functionpeer

import (
	"bytes"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/functioncontrol"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/peerpacket"
	"github.com/NVIDIA/vmctl/pkg/device"
	"testing"
)

func TestCheckpointVFReconnectPreservesPolicyAndRejectsOldSession(t *testing.T) {
	h, e, hp, ep := packetPair(t)
	for _, end := range []*Endpoint{h, e} {
		if err := end.SetVFCapacity(8); err != nil {
			t.Fatal(err)
		}
	}
	h.SetVFCount(8)
	a, err := h.OpenFunction(8)
	if err != nil {
		t.Fatal(err)
	}
	h.SetLocalVport(functioncontrol.VportSnapshot{Admin: 2, Up: true})
	a.SetLocalVport(functioncontrol.VportSnapshot{Admin: 2, Up: true})
	pump := func() {
		for range 6 {
			poll(t, h)
			poll(t, e)
		}
	}
	pump()
	e.Function(8).SetAdmin(0)
	pump()
	oldGeneration := a.generation
	oldNonce := h.nonce
	data, err := e.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	commit, err := e.PrepareRestore(data)
	if err != nil {
		t.Fatal(err)
	}
	commit()
	if err := e.ResumeCheckpoint(); err != nil {
		t.Fatal(err)
	}
	if err := h.ResumeCheckpoint(); err != nil {
		t.Fatal(err)
	}
	hp.members[0].Connected = false
	ep.members[0].Connected = false
	poll(t, h)
	poll(t, e)
	if _, count := e.VFInventory(); count != 8 {
		t.Fatal("restore withdrew VF topology while disconnected", count)
	}
	if _, present := e.Function(8).RemoteVport(); !present {
		t.Fatal("restore lost retained VF observation")
	}
	frame := bytes.Repeat([]byte{0x55}, 64)
	if e.Function(8).TryTransmit(frame) {
		t.Fatal("restored observation granted disconnected traffic")
	}
	hp.members[0].Connected = true
	ep.members[0].Connected = true
	pump()
	if e.checkpointPending {
		t.Fatal("restored inventory never reconciled")
	}
	if a.generation == oldGeneration || h.nonce == oldNonce {
		t.Fatal("transport session reused")
	}
	if a.Enabled() || e.Function(8).admin != 0 {
		t.Fatal("per-VF deny policy lost across reconnect")
	}
	e.Function(8).SetAdmin(2)
	pump()
	stale := peerpacket.EncodeEpochInto(nil, 8, oldGeneration, frame)
	ep.incoming = append(ep.incoming, device.Message{From: "h", Data: stale})
	poll(t, e)
	if _, ok := e.Function(8).TryReceive(); ok {
		t.Fatal("accepted old VF session traffic")
	}
	if !a.TryTransmit(frame) {
		t.Fatal("reconciled VF did not transmit")
	}
	poll(t, e)
	got, ok := e.Function(8).TryReceive()
	if !ok || !bytes.Equal(got, frame) {
		t.Fatal("fresh VF session did not deliver")
	}
	device.ReleasePacketConsume(got)
	// A later genuine disconnect retains normal withdrawal behavior.
	hp.members[0].Connected = false
	ep.members[0].Connected = false
	poll(t, h)
	poll(t, e)
	if _, count := e.VFInventory(); count != 0 {
		t.Fatal("later disconnect failed to withdraw VF topology")
	}
}
