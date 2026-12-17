// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package mpesw

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
)

type modeFixture struct {
	*peerPair
	master, slave *Mode
	active        [2]bool
	calls         [2]int
	fail          [2]byte
}

func newModeFixture(t *testing.T) *modeFixture {
	t.Helper()
	f := &modeFixture{peerPair: newPair(t)}
	for i, p := range []*Peer{f.a, f.b} {
		m, err := p.ConfigureMode(i == 0, func(native bool) byte {
			f.calls[i]++
			if f.fail[i] != 0 {
				return f.fail[i]
			}
			if !native {
				t.Error("native FDB parameter lost")
			}
			f.active[i] = true
			return 0
		}, func() { f.active[i] = false })
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			f.master = m
		} else {
			f.slave = m
		}
	}
	f.pump()
	return f
}
func modeResult(t *testing.T, m *Mode, want byte) {
	t.Helper()
	if done, status := m.Result(); !done || status != want {
		t.Fatalf("result = %v,%d; want done,%d", done, status, want)
	}
}
func TestModeWaitsForSiblingAndRetransmitsWithoutReactivation(t *testing.T) {
	f := newModeFixture(t)
	if f.slave.Begin(true, true) || !f.master.Begin(true, true) {
		t.Fatal("issuer role")
	}
	if done, _ := f.master.Result(); done || f.master.Active() || f.active[1] {
		t.Fatal("completed without peer acknowledgment")
	}
	f.full = true
	f.pump()
	if done, _ := f.master.Result(); done || f.active[1] {
		t.Fatal("queue pressure completed activation")
	}
	f.full = false
	f.a.Poll(f.sendA)
	request := bytes.Clone(f.ab[0])
	f.ab = nil
	f.b.Receive("a", request)
	if !f.active[1] {
		t.Fatal("receiver did not activate")
	}
	f.b.Poll(f.sendB)
	f.ba = nil // Drop ACK; duplicate request must not reactivate.
	f.b.Receive("a", request)
	f.pump()
	modeResult(t, f.master, 0)
	if !f.master.Active() || !f.slave.Active() || f.calls != [2]int{1, 1} {
		t.Fatalf("activation %+v calls %v", f.active, f.calls)
	}
	if f.master.Begin(true, true) {
		t.Fatal("duplicate create allowed")
	}
	if !f.master.Begin(false, false) || f.active[0] {
		t.Fatal("local teardown not immediate")
	}
	if done, _ := f.master.Result(); done {
		t.Fatal("destroy completed before sibling teardown")
	}
	f.pump()
	modeResult(t, f.master, 0)
	if f.active != [2]bool{} {
		t.Fatal("teardown incomplete")
	}
	f.b.Receive("a", request)
	f.pump()
	if f.active != [2]bool{} {
		t.Fatal("older request revived forwarding")
	}
	if !f.master.Begin(true, true) {
		t.Fatal("new activation")
	}
	f.pump()
	modeResult(t, f.master, 0)
}
func TestModeFailureAndResetNeverCompleteStaleActivation(t *testing.T) {
	for _, owner := range []int{0, 1} {
		t.Run(string(rune('0'+owner)), func(t *testing.T) {
			f := newModeFixture(t)
			f.fail[owner] = 9
			if !f.master.Begin(true, true) {
				t.Fatal("begin")
			}
			f.pump()
			modeResult(t, f.master, 9)
			if f.active != [2]bool{} {
				t.Fatal("failed activation left forwarding")
			}
		})
	}
	f := newModeFixture(t)
	f.master.Begin(true, true)
	f.a.Poll(f.sendA)
	staleRequest := bytes.Clone(f.ab[0])
	f.ab = nil
	f.b.Receive("a", staleRequest)
	f.b.Poll(f.sendB)
	staleAck := bytes.Clone(f.ba[0])
	f.ba = nil
	f.master.Cancel()
	modeResult(t, f.master, 4)
	if f.active[0] {
		t.Fatal("cancel retained local forwarding")
	}
	f.a.SetEnabled(true)
	f.pump()
	if f.active != [2]bool{} {
		t.Fatal("new session retained old mode")
	}
	f.a.Receive("b", staleAck)
	f.b.Receive("a", staleRequest)
	modeResult(t, f.master, 4)
	if f.active != [2]bool{} {
		t.Fatal("stale command revived forwarding")
	}
	if !f.master.Begin(true, true) {
		t.Fatal("explicit new activation")
	}
	f.pump()
	modeResult(t, f.master, 0)
	f.b.Connect("")
	if f.active[1] {
		t.Fatal("disconnect did not revoke owning frontend immediately")
	}
}
func TestModeRejectsForgedMalformedAndWrongTokenAcknowledgments(t *testing.T) {
	f := newModeFixture(t)
	f.master.Begin(true, true)
	f.a.Poll(f.sendA)
	request := bytes.Clone(f.ab[0])
	f.ab = nil
	for _, offset := range []int{9, 10, 16, 24, 40, 41, 47} {
		wire := bytes.Clone(request)
		if offset == 16 || offset == 24 {
			wire[offset] ^= 1
		} else {
			wire[offset] = 0xff
		}
		f.b.Receive("a", wire)
	}
	f.b.Receive("host", request)
	f.b.Receive("a", request[:47])
	f.b.Receive("a", append(bytes.Clone(request), 0))
	if f.active[1] {
		t.Fatal("invalid activation accepted")
	}
	f.b.Receive("a", request)
	f.b.Poll(f.sendB)
	ack := bytes.Clone(f.ba[0])
	f.ba = nil
	for _, offset := range []int{9, 10, 16, 24, 32, 40, 47} {
		wire := bytes.Clone(ack)
		if offset == 16 || offset == 24 {
			wire[offset] ^= 1
		} else {
			wire[offset] = 0xff
		}
		f.a.Receive("b", wire)
	}
	f.a.Receive("host", ack)
	if done, _ := f.master.Result(); done {
		t.Fatal("forged acknowledgment completed activation")
	}
	f.a.Receive("b", ack)
	modeResult(t, f.master, 0)
	binary.BigEndian.PutUint64(request[32:], f.slave.remoteToken)
	request[40] = 0
	f.b.Receive("a", request)
	if !f.active[1] {
		t.Fatal("same-token replacement executed")
	}
}
func TestModeRecoveryRevokesBeforeFreshHandshakeAndTokenExhaustion(t *testing.T) {
	f := newModeFixture(t)
	f.master.Begin(true, true)
	f.pump()
	modeResult(t, f.master, 0)
	lower := f.a.header(1)
	lower[9] = 1
	f.b.remoteEpoch++
	f.b.Receive("a", lower)
	if f.active[1] {
		t.Fatal("recovery retained local authority")
	}
	f.pump()
	if f.active != [2]bool{} {
		t.Fatal("recovered session automatically reactivated")
	}
	f.master.token = math.MaxUint64
	if f.master.Begin(true, true) {
		t.Fatal("request token wrapped")
	}
}

func TestModeResetInvalidatesUnconsumedSuccess(t *testing.T) {
	f := newModeFixture(t)
	f.master.Begin(true, true)
	f.pump() // ACK arrived, but firmware has not consumed Result yet.
	if !f.master.done || f.master.status != 0 {
		t.Fatal("missing successful acknowledgment")
	}
	f.a.Reset()
	modeResult(t, f.master, 4)
	if f.active[0] {
		t.Fatal("reset retained local mode")
	}
	f.a.SetEnabled(true)
	f.pump()
	modeResult(t, f.master, 4)
	if f.active != [2]bool{} {
		t.Fatal("reconnect retained completed old activation")
	}
}

func TestControllerQueryDoesNotResurrectModeAfterPeerRecovery(t *testing.T) {
	f := newModeFixture(t)
	c := New(NewModeBackend(f.master))
	create := make([]byte, 16)
	binary.BigEndian.PutUint16(create, Create)
	create[8], create[10] = 0x80, 2
	out := make([]byte, 16)
	if status := c.Command(Create, create, out); status != Pending {
		t.Fatal("expected coordinated pending create", status)
	}
	f.pump()
	if status := c.Command(Create, create, out); status != 0 {
		t.Fatal(status)
	}
	f.b.Reset()
	f.b.SetEnabled(true)
	f.pump()
	query := make([]byte, 16)
	binary.BigEndian.PutUint16(query, Query)
	if status := c.Command(Query, query, out); status != 0 || out[10] != 0 {
		t.Fatalf("query revived old LAG: %d %x", status, out)
	}
}
