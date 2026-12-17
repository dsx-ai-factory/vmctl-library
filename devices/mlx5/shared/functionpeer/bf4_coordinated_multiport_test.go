//go:build !connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package functionpeer

import (
	"bytes"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/mpesw"
	"github.com/NVIDIA/vmctl/pkg/device"
	"testing"
)

func TestMultiportSiblingChannelOwnershipAndMembership(t *testing.T) {
	a := &bus{self: "a", members: []device.PeerInfo{{ID: "b", Port: "dpu-b", Connected: true}}}
	b := &bus{self: "b", members: []device.PeerInfo{{ID: "a", Port: "dpu", Connected: true}}}
	a.target, b.target = b, a
	primary, _ := newProfilePeerPlane(a, true, 0)
	secondary, _ := newProfilePeerPlane(b, true, 1)
	calls := 0
	if _, err := primary.ConfigureMultiportMode(func(bool) byte { return 0 }, func() {}); err == nil {
		t.Fatal("mode without channel")
	}
	if err := primary.EnableMultiportChannel(func(mpesw.Packet) { t.Error("wrong owner callback") }); err != nil {
		t.Fatal(err)
	}
	if err := secondary.EnableMultiportChannel(func(packet mpesw.Packet) {
		calls++
		if packet.Vport != 1 {
			t.Error("wrong vport")
		}
	}); err != nil {
		t.Fatal(err)
	}
	if err := primary.EnableMultiportChannel(func(mpesw.Packet) {}); err == nil {
		t.Fatal("receiver replaced")
	}
	pump := func() {
		for range 10 {
			poll(t, primary)
			poll(t, secondary)
		}
	}
	pump()
	if !primary.MultiportReady() || !secondary.MultiportReady() {
		t.Fatal("sibling handshake")
	}
	primary.SetMultiportEnabled(true)
	secondary.SetMultiportEnabled(true)
	pump()
	var active [2]bool
	masterMode, err := primary.ConfigureMultiportMode(func(bool) byte { active[0] = true; return 0 }, func() { active[0] = false })
	if err != nil {
		t.Fatal(err)
	}
	slaveMode, err := secondary.ConfigureMultiportMode(func(bool) byte { active[1] = true; return 0 }, func() { active[1] = false })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := primary.ConfigureMultiportMode(func(bool) byte { return 0 }, func() {}); err == nil {
		t.Fatal("mode backend replaced")
	}
	if slaveMode.Begin(true, true) || !masterMode.Begin(true, true) {
		t.Fatal("native attachment did not constrain issuer")
	}
	pump()
	if done, status := masterMode.Result(); !done || status != 0 || active != [2]bool{true, true} {
		t.Fatal("native mode activation")
	}
	packet := mpesw.Packet{SourceOwner: 2, TargetLease: 1, Deliver: true, Vport: 1, Frame: bytes.Repeat([]byte{0x52}, 64)}
	if !primary.SendMultiport(packet) {
		t.Fatal("send")
	}
	pump()
	if calls != 1 {
		t.Fatal("missing real sibling delivery")
	}
	// Native host packets do not become sibling traffic, even with a valid
	// captured wire format. Membership is separate from the host grant.
	primary.SendMultiport(packet)
	forged := bytes.Clone(b.incoming[0].Data)
	b.incoming = nil
	b.incoming = append(b.incoming, device.Message{From: "host", Data: forged})
	pump()
	if calls != 1 {
		t.Fatal("host acquired sibling authority")
	}
	b.members = append(b.members, device.PeerInfo{ID: "other", Port: "dpu", Connected: true})
	pump()
	if active[1] {
		t.Fatal("ambiguous membership retained local mode")
	}
	if secondary.MultiportReady() || secondary.SendMultiport(packet) {
		t.Fatal("ambiguous sibling accepted")
	}
	b.incoming = append(b.incoming, device.Message{From: "a", Data: forged})
	pump()
	if calls != 1 {
		t.Fatal("ambiguous receiver admitted packet")
	}
	b.members = b.members[:1]
	b.members[0].Port = "host"
	pump()
	if secondary.MultiportReady() {
		t.Fatal("host membership authorized sibling")
	}
	b.members[0].Port = "dpu"
	pump()
	secondary.SetMultiportEnabled(true)
	pump()
	if !secondary.MultiportReady() {
		t.Fatal("reconnect")
	}
	primary.SetMultiportEnabled(true)
	pump()
	if !primary.SendMultiport(packet) {
		t.Fatal("fresh send")
	}
	pump()
	if calls != 2 {
		t.Fatal("fresh session did not deliver")
	}
	secondary.Reset()
	pump()
	if secondary.SendMultiport(packet) {
		t.Fatal("reset left channel enabled")
	}
	host, _ := newProfilePeerPlane(a, false, 0)
	if err := host.EnableMultiportChannel(func(mpesw.Packet) {}); err == nil {
		t.Fatal("host enabled sibling channel")
	}
}

func TestMultiportAdmissionNotifiesOnlyOnChange(t *testing.T) {
	b := &bus{self: "a"}
	e, _ := newProfilePeerPlane(b, true, 0)
	if err := e.EnableMultiportChannel(func(mpesw.Packet) {}); err != nil {
		t.Fatal(err)
	}
	var wakes wakeCounter
	e.SetNotifier(&wakes)
	for range 100 {
		e.SetMultiportEnabled(false)
	}
	if wakes != 0 {
		t.Fatalf("unchanged admission rescheduled owner %d times", wakes)
	}
	e.SetMultiportEnabled(true)
	if wakes != 1 {
		t.Fatal("transition did not notify")
	}
	for range 100 {
		e.SetMultiportEnabled(true)
	}
	if wakes != 1 {
		t.Fatal("unchanged live admission rescheduled owner")
	}
	e.SetMultiportEnabled(false)
	if wakes != 2 {
		t.Fatal("revocation did not notify")
	}
}

func TestSharedSwitchTransportsAreExclusive(t *testing.T) {
	for _, coordinatedFirst := range []bool{false, true} {
		e, err := newProfilePeerPlane(&bus{self: "a"}, true, 0)
		if err != nil {
			t.Fatal(err)
		}
		if coordinatedFirst {
			if err := e.EnableMultiportChannel(func(mpesw.Packet) {}); err != nil {
				t.Fatal(err)
			}
			if _, err := e.EnableMultiportUplink(func([]byte) {}); err == nil {
				t.Fatal("two forwarding backends admitted")
			}
		} else {
			if _, err := e.EnableMultiportUplink(func([]byte) {}); err != nil {
				t.Fatal(err)
			}
			if err := e.EnableMultiportChannel(func(mpesw.Packet) {}); err == nil {
				t.Fatal("two forwarding backends admitted")
			}
		}
	}
}
