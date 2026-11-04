// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package ibdevice

import (
	"bytes"
	"testing"
	"time"

	"github.com/nvidia-dev/vmctl/pkg/device"
)

type fakePeers struct {
	id    device.PeerID
	other *fakePeers
	port  string
	up    bool
	full  bool
	input []device.Message
	extra []device.PeerInfo
}

func (p *fakePeers) List() []device.PeerInfo {
	list := append([]device.PeerInfo{}, p.extra...)
	if p.other != nil {
		list = append(list, device.PeerInfo{ID: p.other.id, Port: p.other.port, Connected: p.up})
	}
	return list
}
func (p *fakePeers) TrySend(to device.PeerID, data []byte) device.SendResult {
	if p.other == nil || to != p.other.id {
		return device.SendUnauthorized
	}
	if !p.up {
		return device.SendDisconnected
	}
	if p.full {
		return device.SendFull
	}
	p.other.input = append(p.other.input, device.Message{From: p.id, Data: bytes.Clone(data)})
	return device.SendQueued
}
func (p *fakePeers) TryReceive() (device.Message, bool) {
	if len(p.input) == 0 {
		return device.Message{}, false
	}
	m := p.input[0]
	p.input = p.input[1:]
	return m, true
}

func cablePair(t *testing.T) (*cable, *cable, *fakePeers, *fakePeers) {
	t.Helper()
	a := &fakePeers{id: "A", port: "a", up: true}
	b := &fakePeers{id: "B", port: "b", up: true}
	a.other, b.other = b, a
	x, y := newCable(a, "a"), newCable(b, "b")
	if err := x.start([16]byte{1}); err != nil {
		t.Fatal(err)
	}
	if err := y.start([16]byte{2}); err != nil {
		t.Fatal(err)
	}
	connect(t, x, y)
	return x, y, a, b
}

func poll(t *testing.T, c *cable) {
	t.Helper()
	if err := c.Poll(); err != nil {
		t.Fatal(err)
	}
}
func connect(t *testing.T, a, b *cable) {
	t.Helper()
	for i := 0; i < 8; i++ {
		poll(t, a)
		poll(t, b)
	}
	if !a.Connected() || !b.Connected() {
		t.Fatal("hello exchange did not connect the cable")
	}
}

func TestCableHandshakeAndBidirectionalPayload(t *testing.T) {
	a, b, _, _ := cablePair(t)
	for _, pair := range [][2]*cable{{a, b}, {b, a}} {
		payload := []byte{0, 1, 2, 3, 255}
		if result := pair[0].Transmit(payload); result != device.SendQueued {
			t.Fatalf("send: %d", result)
		}
		payload[0] = 42
		poll(t, pair[1])
		got, ok := pair[1].Receive()
		if !ok || !bytes.Equal(got, []byte{0, 1, 2, 3, 255}) {
			t.Fatalf("payload: %x %v", got, ok)
		}
	}
}

func TestResetGenerationDropsAlreadyQueuedTraffic(t *testing.T) {
	a, b, ap, bp := cablePair(t)
	old := a.envelope(cableData, []byte("old"))
	b.Reset()
	if b.Connected() {
		t.Fatal("reset retained connected state")
	}
	bp.input = append(bp.input, device.Message{From: ap.id, Data: old})
	poll(t, b)
	if data, ok := b.Receive(); ok {
		t.Fatalf("delivered old-generation data: %q", data)
	}
	// The unchanged endpoint must observe disconnect even if the peer's hello
	// already acknowledges its generation, so its model flushes old QPs.
	poll(t, a)
	if a.Connected() {
		t.Fatal("peer reset did not produce a disconnect observation")
	}
	connect(t, a, b)
	bp.input = append(bp.input, device.Message{From: ap.id, Data: old})
	poll(t, b)
	if _, ok := b.Receive(); ok {
		t.Fatal("old packet survived a completed new handshake")
	}
	if result := a.Transmit([]byte("new")); result != device.SendQueued {
		t.Fatalf("new send %d", result)
	}
	poll(t, b)
	got, ok := b.Receive()
	if !ok || string(got) != "new" {
		t.Fatalf("new transfer %q %v", got, ok)
	}
}

func TestPeerRestartChallengesNewIncarnation(t *testing.T) {
	a, b, ap, bp := cablePair(t)
	old := b.envelope(cableData, []byte("old"))
	oldHello := b.envelope(cableHello, nil)
	oldEpoch := a.local.epoch
	b2 := newCable(bp, "b")
	if err := b2.start([16]byte{3}); err != nil {
		t.Fatal(err)
	}
	poll(t, b2)
	poll(t, a)
	if a.Connected() || a.local.epoch <= oldEpoch {
		t.Fatal("new incarnation was accepted without a fresh generation challenge")
	}
	connect(t, a, b2)
	currentEpoch := a.local.epoch
	ap.input = append(ap.input, device.Message{From: bp.id, Data: oldHello})
	poll(t, a)
	if !a.Connected() || a.local.epoch != currentEpoch {
		t.Fatal("retired attachment hello disturbed the current connection")
	}
	ap.input = append(ap.input, device.Message{From: bp.id, Data: old})
	poll(t, a)
	if _, ok := a.Receive(); ok {
		t.Fatal("restarted peer's old incarnation delivered data")
	}
}

func TestRepeatedFunctionResetRejectsOldTrafficInBothDirections(t *testing.T) {
	a, b, ap, bp := cablePair(t)
	for _, reset := range []*cable{a, b, a, b} {
		oldA := a.envelope(cableData, []byte("old A"))
		oldB := b.envelope(cableData, []byte("old B"))
		oldHelloA := a.envelope(cableHello, nil)
		oldHelloB := b.envelope(cableHello, nil)
		// Exercise both an admitted receive and a packet waiting in the peer
		// transport. Neither may survive reset and the new handshake.
		if got := a.Transmit([]byte("queued A")); got != device.SendQueued {
			t.Fatalf("queue A: %d", got)
		}
		if got := b.Transmit([]byte("queued B")); got != device.SendQueued {
			t.Fatalf("queue B: %d", got)
		}
		poll(t, reset)
		reset.Reset()
		connect(t, a, b)
		ap.input = append(ap.input, device.Message{From: bp.id, Data: oldHelloB}, device.Message{From: bp.id, Data: oldB})
		bp.input = append(bp.input, device.Message{From: ap.id, Data: oldHelloA}, device.Message{From: ap.id, Data: oldA})
		poll(t, a)
		poll(t, b)
		if !a.Connected() || !b.Connected() {
			t.Fatal("old hello disturbed the recovered connection")
		}
		for _, c := range []*cable{a, b} {
			if data, ok := c.Receive(); ok {
				t.Fatalf("reset admitted old traffic on %s: %q", c.port, data)
			}
		}
		if got := a.Transmit([]byte("new A")); got != device.SendQueued {
			t.Fatalf("send A after reset: %d", got)
		}
		if got := b.Transmit([]byte("new B")); got != device.SendQueued {
			t.Fatalf("send B after reset: %d", got)
		}
		poll(t, a)
		poll(t, b)
		for _, receive := range []struct {
			c    *cable
			want string
		}{{a, "new B"}, {b, "new A"}} {
			if got, ok := receive.c.Receive(); !ok || string(got) != receive.want {
				t.Fatalf("fresh transfer on %s: %q %v", receive.c.port, got, ok)
			}
		}
	}
}

func TestDisconnectAndReconnectRequireNewHandshake(t *testing.T) {
	a, b, ap, bp := cablePair(t)
	old := b.envelope(cableData, []byte("old"))
	ap.up, bp.up = false, false
	poll(t, a)
	poll(t, b)
	if a.Connected() || b.Connected() {
		t.Fatal("offline peer appears connected")
	}
	if a.Transmit([]byte("x")) != device.SendDisconnected {
		t.Fatal("disconnected send was accepted")
	}
	ap.up, bp.up = true, true
	connect(t, a, b)
	ap.input = append(ap.input, device.Message{From: bp.id, Data: old})
	poll(t, a)
	if _, ok := a.Receive(); ok {
		t.Fatal("old connection packet survived reconnect")
	}
}

func TestCableAdmissionAndQueueBound(t *testing.T) {
	a, b, ap, _ := cablePair(t)
	if a.Transmit(nil) != device.SendInvalid || a.Transmit(make([]byte, device.MaxMessageSize)) != device.SendInvalid {
		t.Fatal("invalid size accepted")
	}
	ap.full = true
	if a.Transmit([]byte("x")) != device.SendFull {
		t.Fatal("backpressure lost")
	}
	ap.full = false
	for i := 0; i < cableQueue+10; i++ {
		if a.Transmit([]byte{1}) != device.SendQueued {
			t.Fatal("send failed")
		}
	}
	for i := 0; i < 6; i++ {
		poll(t, b)
	}
	if len(b.queue) != cableQueue || b.drops != 10 {
		t.Fatalf("queue depth %d drops %d", len(b.queue), b.drops)
	}
	for range cableQueue {
		if _, ok := b.Receive(); !ok {
			t.Fatal("missing admitted packet")
		}
	}
	if _, ok := b.Receive(); ok {
		t.Fatal("queue has unexpected extra packet")
	}
}

func TestCableAuthenticatesSourceRoleAndMembership(t *testing.T) {
	a, b, ap, bp := cablePair(t)
	ap.input = append(ap.input, device.Message{From: "different-device", Data: b.envelope(cableData, []byte("other"))})
	poll(t, a)
	if _, ok := a.Receive(); ok {
		t.Fatal("delivered data from wrong logical member")
	}
	wrong := b.envelope(cableData, []byte("wrong role"))
	wrong[6] = 'a'
	ap.input = append(ap.input, device.Message{From: bp.id, Data: wrong})
	if err := a.Poll(); err == nil {
		t.Fatal("accepted wrong sender role")
	}
	ap.extra = []device.PeerInfo{{ID: "duplicate", Port: "b", Connected: true}}
	if err := a.Poll(); err == nil {
		t.Fatal("accepted ambiguous cable topology")
	}
}

func TestCableRejectsMalformedEnvelope(t *testing.T) {
	for _, modify := range []func([]byte) []byte{
		func(b []byte) []byte { return b[:20] },
		func(b []byte) []byte { b[4] = 2; return b },
		func(b []byte) []byte { b[5] = 9; return b },
		func(b []byte) []byte { clear(b[8:32]); return b },
		func(b []byte) []byte { b[5] = cableHello; return b },
	} {
		a, b, ap, bp := cablePair(t)
		ap.input = append(ap.input, device.Message{From: bp.id, Data: modify(b.envelope(cableData, []byte{1}))})
		if err := a.Poll(); err == nil {
			t.Fatal("malformed envelope accepted")
		}
	}
}

func TestHelloRetriesAfterBackpressure(t *testing.T) {
	a, b, ap, _ := cablePair(t)
	a.Reset()
	ap.full = true
	poll(t, a)
	if !a.dirty {
		t.Fatal("full queue lost pending handshake")
	}
	ap.full = false
	connect(t, a, b)
	before := a.lastHello
	a.now = func() time.Time { return before.Add(time.Second) }
	poll(t, a)
	if !a.lastHello.Equal(before.Add(time.Second)) {
		t.Fatal("periodic hello was not sent")
	}
}

func FuzzCableEnvelope(f *testing.F) {
	f.Add([]byte{})
	f.Add([]byte("VMIB"))
	f.Fuzz(func(t *testing.T, data []byte) {
		c := newCable(&fakePeers{}, "a")
		if err := c.start([16]byte{1}); err != nil {
			t.Fatal(err)
		}
		err := c.accept(data)
		if err == nil && len(c.queue) > cableQueue {
			t.Fatal("unbounded receive queue")
		}
	})
}
