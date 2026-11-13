//go:build !connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package functionpeer

import (
	"github.com/NVIDIA/vmctl/pkg/device"
	"testing"
)

func TestMultiportNativeSiblingAuthority(t *testing.T) {
	a := &bus{self: "a", members: []device.PeerInfo{{ID: "b", Port: "dpu-b", Connected: true}}}
	b := &bus{self: "b", members: []device.PeerInfo{{ID: "a", Port: "dpu", Connected: true}}}
	a.target, b.target = b, a
	primary, _ := newProfilePeerPlane(a, true, 0)
	secondary, _ := newProfilePeerPlane(b, true, 1)
	received := 0
	link, err := primary.EnableMultiportUplink(func([]byte) {})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := secondary.EnableMultiportUplink(func([]byte) { received++ }); err != nil {
		t.Fatal(err)
	}
	pump := func() {
		for range 8 {
			if err := primary.Poll(); err != nil {
				t.Fatal(err)
			}
			if err := secondary.Poll(); err != nil {
				t.Fatal(err)
			}
		}
	}
	pump()
	if link.Epoch() == 0 {
		t.Fatal("sibling handshake failed")
	}
	if link.Transmit(make([]byte, 60)) != device.SendQueued {
		t.Fatal("send failed")
	}
	pump()
	if received != 1 {
		t.Fatal("missing sibling wire packet")
	}
	a.members = append(a.members, device.PeerInfo{ID: "intruder", Port: "dpu-b", Connected: true})
	pump()
	if link.Epoch() != 0 || link.Transmit(make([]byte, 60)) != device.SendDisconnected {
		t.Fatal("ambiguous sibling accepted")
	}
	a.members = a.members[:1]
	a.members[0].Port = "host-b"
	pump()
	if link.Epoch() != 0 {
		t.Fatal("host attachment became sibling manager")
	}
}
