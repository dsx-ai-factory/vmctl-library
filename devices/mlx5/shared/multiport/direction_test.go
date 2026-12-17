// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package multiport

import "testing"

func TestPacketExplicitTXDirection(t *testing.T) {
	p := Packet{Kind: FDBPacket, Hops: 1, Table: 7, RootToken: 9, FDBTX: true, Frame: make([]byte, 64)}
	wire, ok := p.Encode(nil)
	if !ok {
		t.Fatal("encode")
	}
	got, ok := DecodePacket(wire)
	if !ok || !got.FDBTX || got.FDBRX {
		t.Fatal("TX continuation lost")
	}
	p.FDBRX = true
	if _, ok := p.Encode(nil); ok {
		t.Fatal("conflicting direction accepted")
	}
	wire[2] |= 2
	if _, ok := DecodePacket(wire); ok {
		t.Fatal("conflicting wire direction accepted")
	}
}
