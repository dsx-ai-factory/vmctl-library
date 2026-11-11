// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package multiport

import (
	"bytes"
	"github.com/NVIDIA/vmctl/pkg/device"
	"testing"
)

func TestRootAcknowledgmentResetAndBackpressure(t *testing.T) {
	a, _ := NewWire(nil)
	b, _ := NewWire(nil)
	a.Connect("b")
	b.Connect("a")
	var ab, ba [][]byte
	blocked := false
	sendA := func(_ string, p []byte) device.SendResult {
		if blocked {
			return device.SendFull
		}
		ab = append(ab, bytes.Clone(p))
		return device.SendQueued
	}
	sendB := func(_ string, p []byte) device.SendResult { ba = append(ba, bytes.Clone(p)); return device.SendQueued }
	pump := func() {
		for range 6 {
			a.Poll(sendA)
			b.Poll(sendB)
			for _, p := range ab {
				b.Receive("a", p)
			}
			ab = nil
			for _, p := range ba {
				a.Receive("b", p)
			}
			ba = nil
		}
	}
	pump()
	calls := 0
	b.SetRootReceiver(func(table uint32, token uint64) byte {
		calls++
		if table != 42 && table != 0 {
			return 5
		}
		return 0
	})
	blocked = true
	op := a.BindRoot(42)
	pump()
	if _, done := op.Result(); done || calls != 0 {
		t.Fatal("unacknowledged root committed")
	}
	busy := a.BindRoot(7)
	if status, done := busy.Result(); !done || status != 6 {
		t.Fatal("concurrent root request accepted")
	}
	blocked = false
	pump()
	if status, done := op.Result(); !done || status != 0 || calls != 1 {
		t.Fatal("root acknowledgment failed")
	}
	op = a.BindRoot(43)
	pump()
	if status, done := op.Result(); !done || status != 5 {
		t.Fatal("missing table accepted")
	}
	op = a.BindRoot(0)
	pump()
	if status, done := op.Result(); !done || status != 0 {
		t.Fatal("release failed")
	}
	op = a.BindRoot(42)
	a.Poll(sendA)
	a.Reset()
	pump()
	if status, done := op.Result(); !done || status != 8 {
		t.Fatal("reset retained pending authority")
	}
}

func TestPacketMetadataBoundsAndReservedBits(t *testing.T) {
	p := Packet{Kind: ManagerPacket, Hops: 2, TagSet: true, FDBRX: true, FlowTag: 0x123456, RegisterA: 17, RegisterB: 19, Frame: bytes.Repeat([]byte{0xa5}, maxFrame)}
	for i := range p.Misc {
		p.Misc[i] = byte(i)
	}
	for i := range p.Metadata {
		p.Metadata[i] = byte(255 - i)
	}
	encoded, ok := p.Encode(nil)
	if !ok || len(encoded)+wireHeader > device.MaxMessageSize {
		t.Fatal("MTU exceeds native transport")
	}
	got, ok := DecodePacket(encoded)
	if !ok || got.Misc != p.Misc || got.Metadata != p.Metadata || got.RegisterA != 17 || got.RegisterB != 19 || got.FlowTag != p.FlowTag || !got.TagSet || !got.FDBRX || !bytes.Equal(got.Frame, p.Frame) {
		t.Fatal("steering context corrupted")
	}
	for _, offset := range []int{3, 28, 29, 31} {
		bad := bytes.Clone(encoded)
		bad[offset] = 1
		if _, ok := DecodePacket(bad); ok {
			t.Fatal("reserved byte accepted", offset)
		}
	}
	for _, hops := range []byte{0, MaxHops + 1, 255} {
		bad := bytes.Clone(encoded)
		bad[1] = hops
		if _, ok := DecodePacket(bad); ok {
			t.Fatal("invalid hop count accepted")
		}
	}
	for n := range PacketHeader + 14 {
		if _, ok := DecodePacket(encoded[:n]); ok {
			t.Fatal("truncated packet accepted", n)
		}
	}
}
