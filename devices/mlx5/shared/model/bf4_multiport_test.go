//go:build !connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"bytes"
	"encoding/binary"
	"github.com/NVIDIA/vmctl/pkg/device"
	"testing"
)

type siblingWire struct {
	epoch   uint64
	wire    *testLink
	blocked bool
}

func (s *siblingWire) Epoch() uint64 { return s.epoch }
func (s *siblingWire) Transmit(p []byte) device.SendResult {
	if s.epoch == 0 {
		return device.SendDisconnected
	}
	if s.blocked {
		return device.SendFull
	}
	if s.wire.TryTransmit(p) {
		return device.SendQueued
	}
	return device.SendFull
}
func activateMultiport(t *testing.T, m *Model) {
	t.Helper()
	// This fixture isolates egress routing from the unfinished shared FDB backend.
	m.multiportFDB = multiportBackend{m}
	in := make([]byte, 16)
	in[8], in[10] = 0x80, 2
	ownerStatus(t, m, 0x840, in, 16, 0)
}

func TestHWSRemoteUplinkNeverFallsBackToLocalWire(t *testing.T) {
	m, mem, local, uid, uar, sqn, rtc, target, root, group := userEntryFixture(t)
	peer := &siblingWire{epoch: 17, wire: &testLink{}}
	m.enabled = false
	if err := m.ConfigureMultiportUplink(4, peer); err != nil {
		t.Fatal(err)
	}
	m.enabled = true
	// A wire channel alone is insufficient to activate the driver's shared-FDB mode.
	create := make([]byte, 16)
	create[8], create[10] = 0x80, 2
	ownerStatus(t, m, 0x840, create, 16, 2)
	activateMultiport(t, m)
	stc := binary.BigEndian.Uint32(m.hwsLeaves[resourceKey{hwsRTC, rtc}].context[32:36])
	in := stcModify(uid, stc, 1, 0x86, 3, 0)
	binary.BigEndian.PutUint16(in[48:], 4)
	in[52] = 0x80 // An explicit remote owner, never inferred from Ethernet MACs.
	mustCommand(t, m, 0xa01, in)
	frame := ethernetFrame()
	userPostGTA(t, m, mem, uar, sqn, gtaWQE(sqn, rtc, 0, false, frame))
	mustCommand(t, m, 0x936, entryJump(0, root, group, target))
	forward := func() {
		t.Helper()
		if _, err := m.forwardHWSForTest(hostVport, frame); err != nil {
			t.Fatal(err)
		}
		if len(local.tx) != 0 {
			t.Fatal("remote action escaped onto local wire")
		}
	}
	forward()
	if len(peer.wire.tx) != 1 || !bytes.Equal(frame, peer.wire.tx[0]) {
		t.Fatal("remote HWS action did not reach sibling wire")
	}
	peer.epoch = 0
	forward()
	peer.epoch = 18
	forward()
	if len(peer.wire.tx) != 1 {
		t.Fatal("stale rule survived sibling reconnect")
	}
	ownerStatus(t, m, 0x843, make([]byte, 16), 16, 0)
	activateMultiport(t, m)
	forward()
	if len(peer.wire.tx) != 1 {
		t.Fatal("old rule survived LAG reactivation")
	}
	userPostGTA(t, m, mem, uar, sqn, gtaWQE(sqn, rtc, 2, true, frame))
	userPostGTA(t, m, mem, uar, sqn, gtaWQE(sqn, rtc, 4, false, frame))
	forward()
	if len(peer.wire.tx) != 2 {
		t.Fatal("fresh rule did not recover after reactivation")
	}
	peer.blocked = true
	forward()
	if len(peer.wire.tx) != 2 {
		t.Fatal("backpressured wire accepted a frame")
	}
}

func TestMultiportOwnerAndLifecycleGates(t *testing.T) {
	m, _ := bf4HWSManager(t)
	peer := &siblingWire{epoch: 1, wire: &testLink{}}
	if m.ConfigureMultiportUplink(4, peer) == nil {
		t.Fatal("changed live topology")
	}
	m.enabled = false
	if m.ConfigureMultiportUplink(2, peer) == nil {
		t.Fatal("bound local VHCA as sibling")
	}
	if err := m.ConfigureMultiportUplink(4, peer); err != nil {
		t.Fatal(err)
	}
	m.enabled = true
	uid := steeringUID(t, m)
	in := steeringRequest(uid, 16)
	in[8], in[10] = 0x80, 2
	ownerStatus(t, m, 0x840, in, 16, 2)
	activateMultiport(t, m)
	param := make([]byte, 16)
	binary.BigEndian.PutUint16(param, 4)
	param[4] = 0x80
	if !m.validSTCDestination(0x86, param) {
		t.Fatal("valid sibling denied")
	}
	if m.validSTCDestination(0x85, param) {
		t.Fatal("remote host vport accepted as wire")
	}
	param[4] = 0
	if m.validSTCDestination(0x86, param) {
		t.Fatal("foreign owner accepted without valid bit")
	}
	param[4] = 0x80
	binary.BigEndian.PutUint16(param, 6)
	if m.validSTCDestination(0x86, param) {
		t.Fatal("unrelated owner accepted")
	}
	m.Reset()
	if m.multiportState.Active() || m.multiportEpoch != 0 {
		t.Fatal("reset retained peer authority")
	}
}

func TestClassicRemoteWireDestination(t *testing.T) {
	m, _, _, local := managedFixture(t)
	m.eswitchManager = true
	peer := &siblingWire{epoch: 7, wire: &testLink{}}
	m.enabled = false
	if err := m.ConfigureMultiportUplink(4, peer); err != nil {
		t.Fatal(err)
	}
	m.enabled = true
	activateMultiport(t, m)
	table, group := managedTable(t, m, 4, false, false)
	in := managedRule(table, group, 0, 4, 0, 0, 4, 0, uplinkVport)
	in[836] = 0x80
	binary.BigEndian.PutUint16(in[838:], 4)
	mustCommand(t, m, 0x936, in)
	frame := ethernetFrame()
	m.forwardManaged(hostVport, 0, frame)
	if len(local.tx) != 0 || len(peer.wire.tx) != 1 || !bytes.Equal(peer.wire.tx[0], frame) {
		t.Fatal("classic remote destination used wrong wire")
	}
	ownerStatus(t, m, 0x843, make([]byte, 16), 16, 0)
	m.forwardManaged(hostVport, 0, frame)
	if len(local.tx) != 0 || len(peer.wire.tx) != 1 {
		t.Fatal("disabled LAG kept forwarding")
	}
}

func TestSharedSwitchModelBackendsAreExclusive(t *testing.T) {
	for _, coordinatedFirst := range []bool{false, true} {
		m, _, _, _ := managedFixture(t)
		m.enabled, m.initialized = false, false
		m.ConfigureFunction(true, true, 0x020000041001, nil)
		m.ConfigureESwitchManager(true)
		link := &modelMultiportLink{}
		wire := &siblingWire{epoch: 1, wire: &testLink{}}
		if coordinatedFirst {
			if err := m.ConfigureMultiportForwarding(link); err != nil {
				t.Fatal(err)
			}
			if err := m.ConfigureMultiportUplink(4, wire); err == nil {
				t.Fatal("two forwarding backends admitted")
			}
		} else {
			if err := m.ConfigureMultiportUplink(4, wire); err != nil {
				t.Fatal(err)
			}
			if err := m.ConfigureMultiportForwarding(link); err == nil {
				t.Fatal("two forwarding backends admitted")
			}
		}
	}
}
