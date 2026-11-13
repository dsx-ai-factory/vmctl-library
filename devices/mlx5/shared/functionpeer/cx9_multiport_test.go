//go:build connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package functionpeer

import (
	"fmt"
	"github.com/NVIDIA/vmctl/pkg/device"
	"testing"
)

func TestCX9MultiportFourManagerAuthority(t *testing.T) {
	routes := map[device.PeerID]*routedPCCBus{}
	var ends [4]*Endpoint
	var links [4][4]*SiblingUplink
	var received [4]int
	for i := range ends {
		id := device.PeerID(fmt.Sprint(i))
		routes[id] = &routedPCCBus{bus: bus{self: id}, routes: routes}
	}
	for i := range ends {
		b := routes[device.PeerID(fmt.Sprint(i))]
		for j := range ends {
			if i == j {
				continue
			}
			role := "ecpf"
			if j != 0 {
				role += fmt.Sprint(j)
			}
			b.members = append(b.members, device.PeerInfo{ID: device.PeerID(fmt.Sprint(j)), Port: role, Connected: true})
		}
		var err error
		ends[i], err = NewConnectX9Plane(b, true, uint8(i))
		if err != nil {
			t.Fatal(err)
		}
		for j := range ends {
			if i == j {
				continue
			}
			links[i][j], err = ends[i].EnableMultiportPeer(uint8(j), func([]byte) { received[i]++ })
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	pump := func() {
		for range 12 {
			for _, e := range ends {
				if err := e.Poll(); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	pump()
	for i := range ends {
		for j, l := range links[i] {
			if l == nil {
				continue
			}
			if l.Epoch() == 0 || l.Transmit(make([]byte, 60)) != device.SendQueued {
				t.Fatalf("%d -> %d unavailable", i, j)
			}
		}
	}
	pump()
	for i, n := range received {
		if n != 3 {
			t.Fatalf("plane %d received %d", i, n)
		}
	}
	b := routes["0"]
	b.members = append(b.members, device.PeerInfo{ID: "intruder", Port: "ecpf2", Connected: true})
	pump()
	if links[0][2].Epoch() != 0 {
		t.Fatal("ambiguous peer remained connected")
	}
	if links[0][1].Epoch() == 0 || links[0][3].Epoch() == 0 {
		t.Fatal("one ambiguous peer disabled other sessions")
	}
	b.members = b.members[:3]
	b.members[1].Port = "host2"
	pump()
	if links[0][2].Epoch() != 0 {
		t.Fatal("host attachment became manager")
	}
}
