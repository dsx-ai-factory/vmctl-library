//go:build !connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package functionpeer

import (
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/functioncontrol"
	"github.com/NVIDIA/vmctl/pkg/device"
	"testing"
)

type bus struct {
	members  []device.PeerInfo
	incoming []device.Message
	target   *bus
	self     device.PeerID
	full     bool
}

func (b *bus) List() []device.PeerInfo { return b.members }
func (b *bus) TrySend(to device.PeerID, data []byte) device.SendResult {
	if b.full {
		return device.SendFull
	}
	b.target.incoming = append(b.target.incoming, device.Message{From: b.self, Data: append([]byte(nil), data...)})
	return device.SendQueued
}
func (b *bus) TryReceive() (device.Message, bool) {
	if len(b.incoming) == 0 {
		return device.Message{}, false
	}
	m := b.incoming[0]
	b.incoming = b.incoming[1:]
	return m, true
}
func TestAuthorityReconnectAndBackpressure(t *testing.T) {
	hp := &bus{self: "h", members: []device.PeerInfo{{ID: "e", Port: "dpu", Connected: true}}}
	ep := &bus{self: "e", members: []device.PeerInfo{{ID: "h", Port: "host", Connected: true}}}
	hp.target = ep
	ep.target = hp
	h, err := newProfilePeer(hp, false)
	if err != nil {
		t.Fatal(err)
	}
	e, err := newProfilePeer(ep, true)
	if err != nil {
		t.Fatal(err)
	}
	pump := func() {
		t.Helper()
		for range 4 {
			if err := h.Poll(); err != nil {
				t.Fatal(err)
			}
			if err := e.Poll(); err != nil {
				t.Fatal(err)
			}
		}
	}
	e.SetEnabled(true)
	pump()
	if !h.Enabled() {
		t.Fatal("grant did not reach host")
	}
	e.SetEnabled(false)
	pump()
	if h.Enabled() {
		t.Fatal("revoke did not reach host")
	}
	ep.full = true
	e.SetEnabled(true)
	pump()
	if h.Enabled() {
		t.Fatal("full transport fabricated grant")
	}
	ep.full = false
	pump()
	if !h.Enabled() {
		t.Fatal("lost grant retry")
	}
	old := functioncontrol.Message{Kind: functioncontrol.State, Nonce: h.nonce, Enabled: true}.Encode()
	hp.members[0].Connected = false
	pump()
	if h.Enabled() {
		t.Fatal("disconnect retained access")
	}
	hp.members[0].Connected = true
	e.Reset()
	pump()
	if h.Enabled() {
		t.Fatal("reset retained access")
	}
	hp.incoming = append(hp.incoming, device.Message{From: "e", Data: old[:]})
	pump()
	if h.Enabled() {
		t.Fatal("stale grant")
	}
	forged := functioncontrol.Message{Kind: functioncontrol.State, Nonce: h.nonce, Enabled: true}.Encode()
	hp.incoming = append(hp.incoming, device.Message{From: "intruder", Data: forged[:]})
	pump()
	if h.Enabled() {
		t.Fatal("unauthorized grant")
	}
	e.SetEnabled(true)
	pump()
	if !h.Enabled() {
		t.Fatal("recovery")
	}
	hp.members = append(hp.members, device.PeerInfo{ID: "other", Port: "dpu", Connected: true})
	if err := h.Poll(); err == nil || h.Enabled() {
		t.Fatal("ambiguous authority accepted")
	}
}

func TestPlaneAuthorityIsolation(t *testing.T) {
	var hosts, managers [2]*Endpoint
	var buses [2]*bus
	for plane := range 2 {
		suffix := ""
		if plane == 1 {
			suffix = "1"
		}
		hp := &bus{self: device.PeerID("h" + suffix), members: []device.PeerInfo{{ID: "e", Port: "dpu", Connected: true}, {ID: "e1", Port: "dpu-b", Connected: true}}}
		ep := &bus{self: device.PeerID("e" + suffix), members: []device.PeerInfo{{ID: "h", Port: "host", Connected: true}, {ID: "h1", Port: "host-b", Connected: true}}}
		hp.target, ep.target = ep, hp
		var err error
		hosts[plane], err = newProfilePeerPlane(hp, false, uint8(plane))
		if err != nil {
			t.Fatal(err)
		}
		managers[plane], err = newProfilePeerPlane(ep, true, uint8(plane))
		if err != nil {
			t.Fatal(err)
		}
		buses[plane] = hp
	}
	pump := func() {
		t.Helper()
		for range 5 {
			for i := range 2 {
				if err := hosts[i].Poll(); err != nil {
					t.Fatal(err)
				}
				if err := managers[i].Poll(); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	managers[0].SetEnabled(true)
	pump()
	if !hosts[0].Enabled() || hosts[1].Enabled() {
		t.Fatal("plane zero grant leaked")
	}
	if hosts[0].peer != "e" || hosts[1].peer != "e1" {
		t.Fatal("wrong plane peer")
	}
	forged := functioncontrol.Message{Kind: functioncontrol.State, Nonce: hosts[1].nonce, Enabled: true, Admin: 2}.Encode()
	buses[1].incoming = append(buses[1].incoming, device.Message{From: "e", Data: forged[:]})
	pump()
	if hosts[1].Enabled() {
		t.Fatal("cross-plane grant accepted")
	}
	managers[1].SetEnabled(true)
	pump()
	managers[0].SetEnabled(false)
	pump()
	if hosts[0].Enabled() || !hosts[1].Enabled() {
		t.Fatal("plane revoke leaked")
	}
	managers[0].Reset()
	pump()
	if !hosts[1].Enabled() {
		t.Fatal("reset affected other plane")
	}
	if _, err := newProfilePeerPlane(buses[0], false, 2); err == nil {
		t.Fatal("invalid plane accepted")
	}
}
