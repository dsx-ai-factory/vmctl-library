// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package mpesw

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
)

type peerPair struct {
	a, b     *Peer
	ab, ba   [][]byte
	received []Packet
	full     bool
}

func newPair(t *testing.T) *peerPair {
	t.Helper()
	p := &peerPair{}
	var err error
	p.a, err = NewPeer(func(Packet) { t.Error("unexpected reverse delivery") })
	if err != nil {
		t.Fatal(err)
	}
	p.b, err = NewPeer(func(packet Packet) { packet.Frame = bytes.Clone(packet.Frame); p.received = append(p.received, packet) })
	if err != nil {
		t.Fatal(err)
	}
	p.a.Connect("b")
	p.b.Connect("a")
	p.a.SetEnabled(true)
	p.b.SetEnabled(true)
	p.pump()
	if !p.a.Enabled() || !p.b.Enabled() {
		t.Fatal("handshake")
	}
	return p
}
func (p *peerPair) sendA(id string, b []byte) bool {
	if p.full || id != "b" {
		return false
	}
	p.ab = append(p.ab, bytes.Clone(b))
	return true
}
func (p *peerPair) sendB(id string, b []byte) bool {
	if p.full || id != "a" {
		return false
	}
	p.ba = append(p.ba, bytes.Clone(b))
	return true
}
func (p *peerPair) pump() {
	for range 8 {
		p.a.Poll(p.sendA)
		p.b.Poll(p.sendB)
		ab, ba := p.ab, p.ba
		p.ab, p.ba = nil, nil
		for _, b := range ab {
			p.b.Receive("a", b)
		}
		for _, b := range ba {
			p.a.Receive("b", b)
		}
	}
}
func testPacket() Packet {
	return Packet{SourceOwner: 2, TargetLease: 99, Budget: 64, SourceVport: 7, SourceSQN: 123, FDBRX: true, TagSet: true, Deliver: true, Vport: 2, Hops: 3, Metadata: [32]byte{17, 18}, RegisterB: 0x12345678, FlowTag: 0xabcdef, Frame: bytes.Repeat([]byte{0x51}, 64)}
}
func TestSiblingFramesMetadataAndQueuePressure(t *testing.T) {
	p := newPair(t)
	packet := testPacket()
	if !p.a.Send(packet, p.sendA) {
		t.Fatal("send")
	}
	p.pump()
	got := p.received[0]
	if !bytes.Equal(got.Frame, packet.Frame) || got.Deliver != packet.Deliver || got.Vport != packet.Vport || got.Hops != packet.Hops || got.Metadata != packet.Metadata || got.RegisterB != packet.RegisterB || got.FlowTag != packet.FlowTag || got.SourceOwner != packet.SourceOwner || got.TargetLease != packet.TargetLease || got.Budget != packet.Budget || got.SourceSQN != packet.SourceSQN || got.SourceVport != packet.SourceVport || got.FDBRX != packet.FDBRX || got.TagSet != packet.TagSet {
		t.Fatalf("payload changed %+v", got)
	}
	packet.Deliver, packet.Table = false, 789
	if !p.a.Send(packet, p.sendA) {
		t.Fatal("table send")
	}
	p.pump()
	if p.received[1].Table != 789 || p.received[1].Deliver {
		t.Fatal("table continuation changed")
	}
	p.full = true
	if p.a.Send(packet, p.sendA) {
		t.Fatal("queue full reported success")
	}
	p.a.SetEnabled(false)
	p.pump()
	if !p.a.dirty {
		t.Fatal("control update lost under pressure")
	}
	p.full = false
	p.pump()
	if p.a.Enabled() || p.b.Enabled() {
		t.Fatal("disable lost under pressure")
	}
	p.a.SetEnabled(true)
	p.pump()
	if !p.a.Enabled() || !p.b.Enabled() {
		t.Fatal("reenable")
	}
}
func TestSiblingResetRejectsStalePacketsAndControl(t *testing.T) {
	p := newPair(t)
	p.a.Send(testPacket(), p.sendA)
	staleFrame := bytes.Clone(p.ab[0])
	p.ab = nil
	staleState := p.a.header(1)
	staleState[9] = 1
	p.a.Reset()
	p.a.SetEnabled(true)
	p.pump()
	if !p.a.Enabled() || !p.b.Enabled() {
		t.Fatal("reset handshake")
	}
	p.b.Receive("a", staleFrame)
	currentRemote := p.b.remoteEpoch
	p.b.Receive("a", staleState)
	if len(p.received) != 0 || p.b.remoteEpoch != currentRemote {
		t.Fatal("stale data delivered or old control rolled back remote generation")
	}
	// A lower generation now triggers a fresh probe. Admission pauses until
	// the current sibling answers; the old state itself cannot restore it.
	p.pump()
	if !p.a.Enabled() || !p.b.Enabled() {
		t.Fatal("current sibling did not answer recovery probe")
	}
	p.b.Receive("intruder", staleFrame)
	p.a.Send(testPacket(), p.sendA)
	p.pump()
	if len(p.received) != 1 {
		t.Fatal("fresh data lost")
	}
	p.b.Connect("")
	p.b.Receive("a", staleFrame)
	if p.b.Ready() || len(p.received) != 1 {
		t.Fatal("disconnected sender admitted")
	}
	p.b.Connect("a")
	p.b.SetEnabled(true)
	p.pump()
	if !p.b.Enabled() {
		t.Fatal("reconnect")
	}
	p.b.epoch = math.MaxUint64
	p.b.Reset()
	p.b.SetEnabled(true)
	p.pump()
	if p.b.Ready() || p.b.Send(testPacket(), p.sendB) {
		t.Fatal("exhausted epoch reused")
	}
}
func TestSiblingMalformedTrafficNeverReachesReceiver(t *testing.T) {
	p := newPair(t)
	p.a.Send(testPacket(), p.sendA)
	wire := bytes.Clone(p.ab[0])
	p.ab = nil
	for _, offset := range []int{9, 10, 15, 16, 24, 32, 33, 36, 44, 80, 82, 83, 84, 98, 111} {
		bad := bytes.Clone(wire)
		if offset == 16 || offset == 24 {
			bad[offset] ^= 1
		} else {
			bad[offset] = 0xff
		}
		p.b.Receive("a", bad)
		if len(p.received) != 0 {
			t.Fatalf("malformed offset %d admitted", offset)
		}
	}
	for size := 8; size < len(wire); size++ {
		p.b.Receive("a", wire[:size])
	}
	p.b.Receive("a", append(bytes.Clone(wire), 0))
	p.b.Receive("host", wire)
	if len(p.received) != 0 {
		t.Fatal("malformed or unauthenticated data delivered")
	}
	if p.b.Receive("a", []byte("MLX5PKT\x01")) {
		t.Fatal("legacy packet channel consumed")
	}
	for _, change := range []func(*Packet){func(p *Packet) { p.Frame = nil }, func(p *Packet) { p.Hops = 9 }, func(p *Packet) { p.FlowTag = 0x1000000 }, func(p *Packet) { p.Table = 1 }, func(p *Packet) { p.Deliver = false }, func(p *Packet) { p.TargetLease = 0 }, func(p *Packet) { p.SourceOwner = 6 }, func(p *Packet) { p.SourceSQN = 0x1000000 }, func(p *Packet) { p.Deliver = false; p.Table = 0x1000000 }} {
		packet := testPacket()
		change(&packet)
		if p.a.Send(packet, p.sendA) {
			t.Fatal("invalid request transmitted")
		}
	}
}

func TestSiblingRestartRecoversWithoutObservedOfflineMembership(t *testing.T) {
	p := newPair(t)
	// Membership is a current snapshot. A rapid restart can finish between two
	// polls, leaving the same peer ID without an observed disconnected state.
	// A new process's random generation need not exceed its predecessor's.
	staleState := p.a.header(1)
	staleState[9] = 1
	var err error
	p.a, err = NewPeer(func(Packet) { t.Error("unexpected reverse packet") })
	if err != nil {
		t.Fatal(err)
	}
	p.a.epoch = 1
	p.a.Connect("b")
	p.a.SetEnabled(true)
	p.pump()
	if !p.a.Ready() || !p.b.Ready() {
		t.Fatal("restarted sibling with lower epoch never re-established the session")
	}
	// Recovery must also invalidate packets bound to the previous session.
	p.b.Receive("a", staleState)
	p.pump()
	if !p.a.Ready() || !p.b.Ready() {
		t.Fatal("old state prevented fresh handshake")
	}
}

func TestSiblingRecoveryRequiresFreshEchoAndRetainsProbeUnderPressure(t *testing.T) {
	p := newPair(t)
	if !p.a.SetTargets([]Target{{Deliver: false, ID: 17, Lease: 99}}) {
		t.Fatal("snapshot")
	}
	p.pump()
	p.a.Send(testPacket(), p.sendA)
	staleFrame := bytes.Clone(p.ab[0])
	p.ab = nil
	staleState := p.a.header(1)
	staleState[9] = 1
	previousLocal, previousRemote := p.b.epoch, p.b.remoteEpoch
	// A complete old state with a lower generation cannot reactivate data.
	p.b.remoteEpoch++
	p.b.Receive("a", staleState)
	if p.b.Ready() || p.b.epoch <= previousLocal || p.b.remoteEpoch != previousRemote+1 {
		t.Fatal("recovery trusted an old generation without a fresh echo")
	}
	p.b.Receive("a", staleFrame)
	if len(p.received) != 0 || p.b.Target(false, 17) != 0 {
		t.Fatal("recovery admitted old frame or target inventory")
	}
	p.b.Receive("a", staleState)
	if p.b.Ready() {
		t.Fatal("stale echo completed recovery")
	}
	p.full = true
	p.pump()
	if !p.b.dirty || p.b.Ready() {
		t.Fatal("full queue lost probe or reopened admission")
	}
	p.full = false
	p.pump()
	if !p.a.Ready() || !p.b.Ready() || p.b.Target(false, 17) != 99 {
		t.Fatal("fresh handshake/inventory did not recover")
	}
	p.a.Send(testPacket(), p.sendA)
	p.pump()
	if len(p.received) != 1 {
		t.Fatal("fresh traffic did not resume")
	}
}

func TestSiblingInvalidStateCannotCancelRecovery(t *testing.T) {
	p := newPair(t)
	lower := p.a.header(1)
	lower[9] = 1
	p.b.remoteEpoch++
	p.b.Receive("a", lower)
	probe, local := p.b.recoveryEpoch, p.b.epoch
	if probe == 0 {
		t.Fatal("missing probe")
	}
	// Same generation with a contradictory enable bit is invalid. It must not
	// clear the in-flight fresh-generation challenge or its queued retry.
	bad := p.a.header(1)
	binary.BigEndian.PutUint64(bad[16:], p.b.remoteEpoch)
	bad[9] = 0
	p.b.Receive("a", bad)
	if p.b.recoveryEpoch != probe || p.b.epoch != local || !p.b.dirty || p.b.Ready() {
		t.Fatal("invalid state mutated recovery")
	}
	p.pump()
	if !p.a.Ready() || !p.b.Ready() {
		t.Fatal("recovery did not finish")
	}
}
