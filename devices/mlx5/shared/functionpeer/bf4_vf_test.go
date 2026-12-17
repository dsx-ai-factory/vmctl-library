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

func TestVFChannelsBindAuthorityFunctionAndAttachmentGeneration(t *testing.T) {
	h, e, hp, ep := packetPair(t)
	for _, endpoint := range []*Endpoint{h, e} {
		if err := endpoint.SetVFCapacity(46); err != nil {
			t.Fatal(err)
		}
	}
	h.SetVFCount(46)
	a, err := h.OpenFunction(1)
	if err != nil {
		t.Fatal(err)
	}
	b, err := h.OpenFunction(46)
	if err != nil {
		t.Fatal(err)
	}
	a.SetLocalVport(functioncontrol.VportSnapshot{Admin: 2, Up: true, CapsValid: true})
	b.SetLocalVport(functioncontrol.VportSnapshot{Admin: 2, Up: true, CapsValid: true})
	pump := func() {
		for range 4 {
			poll(t, h)
			poll(t, e)
		}
	}
	pump()
	ra, rb := e.Function(1), e.Function(46)
	if _, present := ra.RemoteVport(); !present {
		t.Fatal("missing VF observation")
	}
	if total, count := e.VFInventory(); total != 46 || count != 46 {
		t.Fatal(total, count)
	}
	frame := bytes.Repeat([]byte{0x55}, 64)
	if !a.TryTransmit(frame) {
		t.Fatal("VF transmit blocked")
	}
	poll(t, e)
	if _, ok := rb.TryReceive(); ok {
		t.Fatal("VF packet crossed function")
	}
	received, ok := ra.TryReceive()
	if !ok || !bytes.Equal(received, frame) {
		t.Fatal("VF receive")
	}
	device.ReleasePacketConsume(received)
	stale := peerpacket.EncodeEpochInto(nil, 1, a.generation, frame)
	hp.incoming = append(hp.incoming, device.Message{From: "intruder", Data: append([]byte(nil), stale...)})
	poll(t, h)
	if a.count != 0 {
		t.Fatal("unauthorized VF sender")
	}
	a.Close()
	pump()
	newer, err := h.OpenFunction(1)
	if err != nil {
		t.Fatal(err)
	}
	newer.SetLocalVport(functioncontrol.VportSnapshot{Admin: 2, Up: true})
	pump()
	ep.incoming = append(ep.incoming, device.Message{From: "h", Data: stale})
	poll(t, e)
	if _, ok := ra.TryReceive(); ok {
		t.Fatal("old VF generation packet admitted")
	}
	ra.SetAdmin(0)
	pump()
	if newer.Enabled() || !b.Enabled() {
		t.Fatal("per-VF policy isolation failed")
	}
	oldPolicy := functioncontrol.VFPolicy{Function: 1, Admin: 2, Nonce: h.nonce, Generation: a.generation}.Encode()
	hp.incoming = append(hp.incoming, device.Message{From: "e", Data: oldPolicy[:]})
	poll(t, h)
	if newer.Enabled() {
		t.Fatal("old VF policy admitted")
	}
	ra.SetAdmin(2)
	pump()
	if !newer.TryTransmit(frame) {
		t.Fatal("regrant")
	}
	poll(t, e)
	e.SetEnabled(false)
	pump()
	e.SetEnabled(true)
	pump()
	if _, ok := ra.TryReceive(); ok {
		t.Fatal("revocation replayed queued VF traffic")
	}
	// A new control challenge revokes old function generations too.
	oldGeneration := newer.generation
	h.challenge()
	pump()
	if newer.generation == oldGeneration {
		t.Fatal("reconnect reused VF generation")
	}
}
