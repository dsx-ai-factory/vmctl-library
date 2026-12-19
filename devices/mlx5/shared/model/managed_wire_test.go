// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/limits"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/statistics"
	"testing"
	"time"
)

func TestManagedWireSerializationRetainsBurstAndOwnership(t *testing.T) {
	m, _, host, wire := managedFixture(t)
	m.eswitchManager = true
	m.port.admin, m.port.uplinkAdmin = 1, 2
	link := m.PhysicalPacketLink(wire).(*physicalLink)
	now := time.Unix(1, 0)
	link.now = func() time.Time { return now }
	m.SetManagedLinks(host, link)
	first, second := ethernetFrame(), ethernetFrame()
	first[5], second[5] = 1, 2
	want := bytes.Clone(second)
	host.rx = append(host.rx, first, second)
	m.ForwardManaged()
	if len(wire.tx) != 1 {
		t.Fatalf("sent %d, want serialized first frame", len(wire.tx))
	}
	if m.managedWireQueue == nil || m.managedWireQueue.count != 1 {
		t.Fatal("busy port discarded second frame")
	}
	second[5] = 99
	m.ForwardManaged()
	if len(wire.tx) != 1 {
		t.Fatal("serialization debt bypassed")
	}
	now = m.wireSchedule.Next()
	m.ForwardManaged()
	if len(wire.tx) != 2 || !bytes.Equal(wire.tx[1], want) {
		t.Fatal("queued frame lost, reordered or aliased")
	}
	if m.managedWireQueue.count != 0 {
		t.Fatal("delivered frame retained")
	}
}

func TestManagedWireBoundedOverflowAndLifecycle(t *testing.T) {
	m, _, host, wire := managedFixture(t)
	c := &statistics.Collection{}
	m.SetStatistics(c)
	m.eswitchManager = true
	m.port.admin, m.port.uplinkAdmin = 1, 2
	link := m.PhysicalPacketLink(wire).(*physicalLink)
	now := time.Unix(1, 0)
	link.now = func() time.Time { return now }
	m.SetManagedLinks(host, link)
	frame := ethernetFrame()
	m.transmitManagedWire(frame)
	for i := 0; i < limits.SoftwareQueueDepth+1; i++ {
		m.transmitManagedWire(frame)
	}
	if m.managedWireQueue.count != limits.SoftwareQueueDepth {
		t.Fatal("unbounded queue")
	}
	if c.Snapshot()["pf"]["switch_unavailable_drops"] != 1 {
		t.Fatal("overflow not counted")
	}
	m.SetManagedLinks(host, wire)
	m.ForwardManaged()
	if len(wire.tx) != 1 || m.managedWireQueue != nil {
		t.Fatal("rebind replayed old queue")
	}
	m.SetManagedLinks(host, link)
	m.transmitManagedWire(frame)
	m.Reset()
	if m.managedWireQueue != nil {
		t.Fatal("reset retained frames")
	}
}

func TestManagedWireTransportCongestionStillDrops(t *testing.T) {
	m, _, host, wire := managedFixture(t)
	m.eswitchManager = true
	m.port.admin, m.port.uplinkAdmin = 1, 2
	link := m.PhysicalPacketLink(wire).(*physicalLink)
	now := time.Unix(1, 0)
	link.now = func() time.Time { return now }
	m.SetManagedLinks(host, link)
	m.transmitManagedWire(ethernetFrame())
	m.transmitManagedWire(ethernetFrame())
	wire.blocked = true
	now = m.wireSchedule.Next()
	m.ForwardManaged()
	if m.managedWireQueue.count != 0 {
		t.Fatal("transport congestion retained packet")
	}
	m.transmitManagedWire(ethernetFrame())
	if m.managedWireQueue.count != 0 {
		t.Fatal("transport congestion admitted new packet")
	}
	wire.blocked = false
	m.ForwardManaged()
	if len(wire.tx) != 1 {
		t.Fatal("congestion drops replayed")
	}
}

func TestManagedWireLinkDownDoesNotReplay(t *testing.T) {
	m, _, host, wire := managedFixture(t)
	m.eswitchManager = true
	m.port.admin, m.port.uplinkAdmin = 1, 2
	link := m.PhysicalPacketLink(wire).(*physicalLink)
	now := time.Unix(1, 0)
	link.now = func() time.Time { return now }
	m.SetManagedLinks(host, link)
	m.transmitManagedWire(ethernetFrame())
	m.transmitManagedWire(ethernetFrame())
	if m.managedWireQueue == nil || m.managedWireQueue.count != 1 {
		t.Fatal("queue not exercised")
	}
	m.port.admin = 0
	m.syncPhysicalPort()
	if m.managedWireQueue != nil {
		t.Fatal("link down retained queue")
	}
	m.port.admin = 1
	m.syncPhysicalPort()
	m.ForwardManaged()
	if len(wire.tx) != 1 {
		t.Fatal("link up replayed stale frame")
	}
}

func TestManagedWireDeadlineCrossing(t *testing.T) {
	for _, path := range []string{"initial", "retry"} {
		t.Run(path, func(t *testing.T) {
			m, _, host, wire := managedFixture(t)
			m.eswitchManager = true
			m.port.admin, m.port.uplinkAdmin = 1, 2
			link := m.PhysicalPacketLink(wire).(*physicalLink)
			now := time.Unix(1, 0)
			link.now = func() time.Time { return now }
			m.SetManagedLinks(host, link)
			frame := ethernetFrame()
			m.transmitManagedWire(frame)
			if path == "retry" {
				m.transmitManagedWire(frame)
			}
			// The port becomes ready immediately after the busy send attempt.
			deadline := m.wireSchedule.Next()
			now = deadline.Add(-time.Nanosecond)
			link.now = func() time.Time { sample := now; now = deadline; return sample }
			if path == "retry" {
				m.flushManagedWireQueue()
			} else {
				m.transmitManagedWire(frame)
			}
			m.flushManagedWireQueue()
			if len(wire.tx) != 2 {
				t.Fatalf("sent %d frames, want 2", len(wire.tx))
			}
		})
	}
}
