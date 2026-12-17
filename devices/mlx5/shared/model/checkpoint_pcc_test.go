// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/pcc"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/roce"
	"testing"
	"time"
)

func TestCheckpointPCCResponderRetainsReply(t *testing.T) {
	m, mem, link := packetFixture(t)
	base := time.Now()
	m.started = base.Add(-time.Second)
	m.pccReactionPoint = true
	path := roce.Packet{SourceMAC: [6]byte{2, 0, 0, 0, 0, 1}, DestinationMAC: m.port.mac, SourceIP: [4]byte{192, 0, 2, 1}, DestinationIP: [4]byte{192, 0, 2, 2}}
	packet, err := pcc.Request(path, dpa.PCCProbeID{Owner: 1, Process: 2, Sequence: 3})
	if err != nil {
		t.Fatal(err)
	}
	copy(m.roceAddresses[0][12:16], path.DestinationIP[:])
	m.roceAddresses[0][27] = 2
	frame, err := roce.Encode(packet)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.receiveRDMAAt(frame, base); err != nil {
		t.Fatal(err)
	}
	if m.pccResponder.Pending() != 1 {
		t.Fatal("probe not queued")
	}
	link.blocked = true
	m.freezeCheckpointClock(base)
	restored, _, freshLink := checkpointRDMARoundTrip(t, m, mem)
	if restored.pccResponder == nil || restored.pccResponder.Pending() != 1 {
		t.Fatal("reply queue lost")
	}
	if err := restored.pumpRDMA(); err != nil {
		t.Fatal(err)
	}
	if len(freshLink.tx) != 1 || restored.pccResponder.Pending() != 0 {
		t.Fatal("restored reply not delivered")
	}
	response, err := roce.Decode(freshLink.tx[0])
	if err != nil {
		t.Fatal(err)
	}
	rx, _, err := pcc.Match(packet, response)
	if err != nil || rx != uint32(time.Second.Nanoseconds()) {
		t.Fatal("lost probe identity or RX timestamp", rx, err)
	}
	if err := restored.pumpRDMA(); err != nil {
		t.Fatal(err)
	}
	if len(freshLink.tx) != 1 {
		t.Fatal("accepted reply repeated")
	}
}

func TestCheckpointPCCResponderEmptyQueue(t *testing.T) {
	m, mem, _ := packetFixture(t)
	m.pccReactionPoint = true
	responder, err := pcc.NewResponder(256, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	m.pccResponder = responder
	restored, _, _ := checkpointRDMARoundTrip(t, m, mem)
	if !restored.pccReactionPoint || restored.pccResponder == nil || restored.pccResponder.Pending() != 0 {
		t.Fatal("configured drained responder lost")
	}
}
