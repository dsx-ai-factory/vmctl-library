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

func TestPCCResponderAdmissionAndReset(t *testing.T) {
	m, _, link := packetFixture(t)
	path := roce.Packet{SourceMAC: [6]byte{2, 0, 0, 0, 0, 1}, DestinationMAC: m.port.mac, SourceIP: [4]byte{192, 0, 2, 1}, DestinationIP: [4]byte{192, 0, 2, 2}}
	packet, err := pcc.Request(path, dpa.PCCProbeID{Owner: 1, Process: 2, Sequence: 3})
	if err != nil {
		t.Fatal(err)
	}
	frame, err := roce.Encode(packet)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := m.receiveRDMAAt(frame, now); err != nil || m.pccResponder != nil {
		t.Fatal("disabled role responded", err)
	}
	m.pccReactionPoint = true
	if err := m.receiveRDMAAt(frame, now); err != nil || m.pccResponder != nil {
		t.Fatal("unconfigured IP responded", err)
	}
	copy(m.roceAddresses[0][12:16], path.DestinationIP[:])
	m.roceAddresses[0][27] = 2
	if err := m.receiveRDMAAt(frame, now); err != nil || m.pccResponder.Pending() != 1 {
		t.Fatal("local request not queued", err)
	}
	link.blocked = true
	if err := m.pumpRDMAAt(now); err != nil || len(link.tx) != 0 {
		t.Fatal("blocked reply escaped", err)
	}
	m.Reset()
	link.blocked = false
	if err := m.pumpRDMAAt(now.Add(time.Millisecond)); err != nil || len(link.tx) != 0 || m.pccResponder != nil {
		t.Fatal("reply survived reset", err)
	}
}
