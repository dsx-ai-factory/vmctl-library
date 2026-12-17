// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package mpesw

import "testing"

func TestSiblingExplicitTXDirection(t *testing.T) {
	p := newPair(t)
	packet := testPacket()
	packet.FDBRX, packet.FDBTX = false, true
	if !p.a.Send(packet, p.sendA) {
		t.Fatal("send")
	}
	p.pump()
	if len(p.received) != 1 || !p.received[0].FDBTX || p.received[0].FDBRX {
		t.Fatal("TX continuation lost")
	}
	packet.FDBRX = true
	if p.a.Send(packet, p.sendA) {
		t.Fatal("conflicting direction accepted")
	}
}
