// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package multiport

import (
	"bytes"
	"github.com/NVIDIA/vmctl/pkg/device"
	"testing"
)

func TestWireHandshakeResetAndMembership(t *testing.T) {
	var received [][]byte
	a, err := NewWire(nil)
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewWire(func(p []byte) { received = append(received, bytes.Clone(p)) })
	if err != nil {
		t.Fatal(err)
	}
	a.Connect("b")
	b.Connect("a")
	var ab, ba [][]byte
	sendAB := func(id string, p []byte) device.SendResult {
		if id != "b" {
			t.Fatal("wrong peer", id)
		}
		ab = append(ab, bytes.Clone(p))
		return device.SendQueued
	}
	sendBA := func(id string, p []byte) device.SendResult {
		if id != "a" {
			t.Fatal("wrong peer", id)
		}
		ba = append(ba, bytes.Clone(p))
		return device.SendQueued
	}
	pump := func() {
		for range 5 {
			a.Poll(sendAB)
			b.Poll(sendBA)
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
	frame := bytes.Repeat([]byte{0x61}, 60)
	if a.Send(frame, sendAB) != device.SendDisconnected {
		t.Fatal("unconfirmed peer admitted")
	}
	pump()
	if a.Epoch() == 0 || b.Epoch() == 0 {
		t.Fatal("handshake failed")
	}
	beforeA, beforeB := a.Epoch(), b.Epoch()
	if a.Send(frame, sendAB) != device.SendQueued {
		t.Fatal("send failed")
	}
	old := bytes.Clone(ab[0])
	ab = nil
	b.Receive("host", old)
	if len(received) != 0 {
		t.Fatal("host injected sibling traffic")
	}
	b.Receive("a", old)
	if len(received) != 1 || !bytes.Equal(received[0], frame) {
		t.Fatal("packet corrupted")
	}
	b.Reset()
	b.Receive("a", old)
	pump()
	if a.Epoch() == beforeA || b.Epoch() == beforeB || a.Epoch() == 0 || b.Epoch() == 0 {
		t.Fatal("reset failed to renew routing epochs")
	}
	b.Receive("a", old)
	if len(received) != 1 {
		t.Fatal("old packet survived reset")
	}
	if a.Send(frame, sendAB) != device.SendQueued {
		t.Fatal("fresh send failed")
	}
	pump()
	if len(received) != 2 {
		t.Fatal("fresh session did not deliver")
	}
	b.Connect("")
	b.Receive("a", old)
	if b.Epoch() != 0 || len(received) != 2 {
		t.Fatal("disconnected peer retained authority")
	}
}

func TestWireBackpressureAndBounds(t *testing.T) {
	w, err := NewWire(nil)
	if err != nil {
		t.Fatal(err)
	}
	w.Connect("peer")
	calls := 0
	blocked := func(string, []byte) device.SendResult { calls++; return device.SendFull }
	w.Poll(blocked)
	w.Poll(blocked)
	if calls != 2 || !w.hello || w.Epoch() != 0 {
		t.Fatal("blocked handshake was lost")
	}
	for n := range wireHeader {
		p := make([]byte, n)
		copy(p, wireMagic)
		w.Receive("peer", p)
	}
	if w.Epoch() != 0 {
		t.Fatal("truncated input activated session")
	}
	w.remote, w.ready = 1, true
	sent := 0
	send := func(_ string, p []byte) device.SendResult {
		if len(p) > device.MaxMessageSize {
			t.Fatal("exceeded native message bound")
		}
		sent++
		return device.SendQueued
	}
	for _, size := range []int{14, 9216 + 22, maxFrame} {
		if w.Send(make([]byte, size), send) != device.SendQueued {
			t.Fatal("valid frame rejected", size)
		}
	}
	for _, size := range []int{0, 13, maxFrame + 1} {
		if w.Send(make([]byte, size), send) != device.SendInvalid {
			t.Fatal("invalid frame accepted", size)
		}
	}
	if sent != 3 {
		t.Fatal("invalid frame reached transport")
	}
}
