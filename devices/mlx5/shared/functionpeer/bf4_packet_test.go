//go:build !connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package functionpeer

import (
	"bytes"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/peerpacket"
	"github.com/NVIDIA/vmctl/pkg/device"
	"testing"
)

type wakeCounter int

func (n *wakeCounter) Notify() { *n++ }
func packetPair(t *testing.T) (*Endpoint, *Endpoint, *bus, *bus) {
	t.Helper()
	hp := &bus{self: "h", members: []device.PeerInfo{{ID: "e", Port: "dpu", Connected: true}}}
	ep := &bus{self: "e", members: []device.PeerInfo{{ID: "h", Port: "host", Connected: true}}}
	hp.target, ep.target = ep, hp
	h, err := newProfilePeer(hp, false)
	if err != nil {
		t.Fatal(err)
	}
	e, err := newProfilePeer(ep, true)
	if err != nil {
		t.Fatal(err)
	}
	e.SetEnabled(true)
	for range 4 {
		poll(t, h)
		poll(t, e)
	}
	return h, e, hp, ep
}
func poll(t *testing.T, e *Endpoint) {
	t.Helper()
	if err := e.Poll(); err != nil {
		t.Fatal(err)
	}
}
func TestPacketsAuthenticateAndKeepControlProgress(t *testing.T) {
	h, e, hp, _ := packetPair(t)
	var wakes wakeCounter
	h.SetNotifier(&wakes)
	frame := bytes.Repeat([]byte{0xa5}, 1514)
	for i := 0; i < packetDepth+100; i++ {
		if !e.TryTransmit(frame) {
			t.Fatal("send")
		}
	}
	for range 6 {
		poll(t, h)
	}
	if h.count != packetDepth || wakes == 0 {
		t.Fatalf("queue=%d wakes=%d", h.count, wakes)
	}
	// Revocation behind overflowing traffic must still be processed, and discard
	// already queued packets rather than replaying them after another grant.
	e.SetEnabled(false)
	poll(t, e)
	poll(t, h)
	if h.Enabled() || h.count != 0 {
		t.Fatal("packet overflow blocked revocation")
	}
	e.SetEnabled(true)
	poll(t, e)
	poll(t, h)
	hp.incoming = append(hp.incoming,
		device.Message{From: "intruder", Data: peerpacket.Encode(0, frame)},
		device.Message{From: "e", Data: peerpacket.Encode(1, frame)})
	poll(t, h)
	if _, ok := h.TryReceive(); ok {
		t.Fatal("unauthorized peer/function delivered")
	}
	if !e.TryTransmit(frame) {
		t.Fatal("send after grant")
	}
	poll(t, h)
	got, ok := h.TryReceive()
	if !ok || !bytes.Equal(got, frame) {
		t.Fatal("payload changed")
	}
	device.ReleasePacketConsume(got)
	h.SetReceiveReady(func() bool { return false })
	if !h.TryTransmit(frame) {
		t.Fatal("receive readiness blocked transmit")
	}
	if !e.TryTransmit(frame) {
		t.Fatal("send")
	}
	poll(t, h)
	if h.count != 0 {
		t.Fatal("link-down queued receive")
	}
	h.SetReceiveReady(nil)
	if !e.TryTransmit(frame) {
		t.Fatal("send")
	}
	poll(t, h)
	hp.members[0].Connected = false
	poll(t, h)
	if h.count != 0 || h.TryTransmit(frame) {
		t.Fatal("disconnect retained packets")
	}
}
