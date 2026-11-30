// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
//go:build connectx9

// SPDX-License-Identifier: MIT
package functionpeer

import (
	"fmt"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/pcccontrol"
	"github.com/NVIDIA/vmctl/pkg/device"
	"testing"
)

func TestPCCSiblingMembership(t *testing.T) {
	a := &bus{self: "a", members: []device.PeerInfo{{ID: "b", Port: "ecpf1", Connected: true}}}
	b := &bus{self: "b", members: []device.PeerInfo{{ID: "a", Port: "ecpf", Connected: true}}}
	a.target = b
	b.target = a
	primary, _ := newProfilePeerPlane(a, true, 0)
	secondary, _ := newProfilePeerPlane(b, true, 1)
	calls := 0
	primary.EnablePCC(func(_ bool, p []byte) byte { calls++; p[8] = 23; return 0 })
	secondary.EnablePCC(nil)
	pump := func() {
		for range 4 {
			if err := primary.Poll(); err != nil {
				t.Fatal(err)
			}
			if err := secondary.Poll(); err != nil {
				t.Fatal(err)
			}
		}
	}
	pump()
	p := make([]byte, 252)
	if secondary.AccessPCC(true, p) != pcccontrol.Pending {
		t.Fatal("early completion")
	}
	pump()
	if secondary.AccessPCC(true, p) != 0 || p[8] != 23 || calls != 1 {
		t.Fatal("missing real reply", calls)
	}
	b.members = append(b.members, device.PeerInfo{ID: "other", Port: "ecpf", Connected: true})
	pump()
	if secondary.AccessPCC(true, p) != 8 {
		t.Fatal("ambiguous owner accepted")
	}
	b.members = b.members[:1]
	b.members[0].Port = "host"
	pump()
	if secondary.AccessPCC(true, p) != 8 {
		t.Fatal("host granted PCC authority")
	}
}

type routedPCCBus struct {
	bus
	routes map[device.PeerID]*routedPCCBus
}

func (b *routedPCCBus) TrySend(to device.PeerID, data []byte) device.SendResult {
	target := b.routes[to]
	if target == nil {
		return device.SendDisconnected
	}
	target.incoming = append(target.incoming, device.Message{From: b.self, Data: append([]byte(nil), data...)})
	return device.SendQueued
}
func TestPCCFourPlaneConcurrentSessions(t *testing.T) {
	routes := map[device.PeerID]*routedPCCBus{}
	endpoints := make([]*Endpoint, 4)
	for i := range 4 {
		id := device.PeerID(fmt.Sprintf("e%d", i))
		routes[id] = &routedPCCBus{bus: bus{self: id}, routes: routes}
	}
	calls := 0
	for i := range 4 {
		b := routes[device.PeerID(fmt.Sprintf("e%d", i))]
		for j := range 4 {
			if i == j {
				continue
			}
			port := "ecpf"
			if j != 0 {
				port += fmt.Sprint(j)
			}
			b.members = append(b.members, device.PeerInfo{ID: device.PeerID(fmt.Sprintf("e%d", j)), Port: port, Connected: true})
		}
		var err error
		endpoints[i], err = NewConnectX9Plane(b, true, uint8(i))
		if err != nil {
			t.Fatal(err)
		}
		endpoints[i].EnablePCC(func(_ bool, p []byte) byte { calls++; p[8]++; return 0 })
	}
	pump := func() {
		t.Helper()
		for range 8 {
			for _, e := range endpoints {
				if err := e.Poll(); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	pump()
	payloads := [4][]byte{}
	for i := 1; i < 4; i++ {
		payloads[i] = make([]byte, 252)
		payloads[i][8] = byte(i)
		if endpoints[i].AccessPCC(true, payloads[i]) != pcccontrol.Pending {
			t.Fatal("premature reply")
		}
	}
	pump()
	for i := 1; i < 4; i++ {
		if endpoints[i].AccessPCC(true, payloads[i]) != 0 || payloads[i][8] != byte(i+1) {
			t.Fatalf("plane %d lost or crossed reply", i)
		}
	}
	if calls != 3 {
		t.Fatalf("handler calls: %d", calls)
	}
	// A host posing as the primary must not retain register authority.
	b := routes["e3"]
	for i := range b.members {
		if b.members[i].ID == "e0" {
			b.members[i].Port = "host"
		}
	}
	pump()
	if endpoints[3].AccessPCC(true, payloads[3]) != 8 {
		t.Fatal("host retained board authority")
	}
	endpoints[0].Reset()
	pump()
	if endpoints[2].AccessPCC(true, payloads[2]) != pcccontrol.Pending {
		t.Fatal("reset did not establish a new session")
	}
	pump()
	if endpoints[2].AccessPCC(true, payloads[2]) != 0 {
		t.Fatal("sibling session failed after primary reset")
	}
}
