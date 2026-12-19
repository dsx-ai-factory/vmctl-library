// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"testing"
	"time"
)

func TestManagedWireDelayedWake(t *testing.T) {
	m, _, host, wire := managedFixture(t)
	m.eswitchManager = true
	m.port.admin, m.port.uplinkAdmin = 1, 2
	link := m.PhysicalPacketLink(wire).(*physicalLink)
	now := time.Unix(1, 0)
	link.now = func() time.Time { return now }
	m.SetManagedLinks(host, link)
	f := make([]byte, 1564)
	for i := 0; i < 32; i++ {
		f[5] = byte(i)
		m.transmitManagedWire(f)
	}
	step := m.wireSchedule.Next().Sub(now)
	now = now.Add(4 * step)
	m.flushManagedWireQueue()
	if len(wire.tx) != 5 {
		t.Errorf("four intervals elapsed at %s/frame, delivered %d, want 5 including initial frame", step, len(wire.tx))
	}
	now = now.Add(time.Second)
	before := len(wire.tx)
	m.flushManagedWireQueue()
	if n := len(wire.tx) - before; n != 1+int(100*time.Microsecond/step) {
		t.Errorf("long stall sent %d frames", n)
	}
	for m.managedWireQueue.count > 0 {
		now = m.wireSchedule.Next()
		m.flushManagedWireQueue()
	}
	for i, f := range wire.tx {
		if int(f[5]) != i {
			t.Fatal("reordered")
		}
	}
	now = now.Add(time.Hour)
	m.transmitManagedWire(f)
	m.transmitManagedWire(f)
	if len(wire.tx) != 33 || m.wireSchedule.Next() != now.Add(step) {
		t.Fatal("banked idle credit")
	}
}

// A frame admitted just after the previous deadline cannot inherit time
// elapsed while it was still outside the wire queue.
func TestManagedWireLateEnqueue(t *testing.T) {
	m, _, host, wire := managedFixture(t)
	m.eswitchManager = true
	m.port.admin, m.port.uplinkAdmin = 1, 2
	link := m.PhysicalPacketLink(wire).(*physicalLink)
	now := time.Unix(1, 0)
	link.now = func() time.Time { return now }
	m.SetManagedLinks(host, link)
	f := make([]byte, 1564)
	m.transmitManagedWire(f)
	step := m.wireSchedule.Next().Sub(now)
	deadline := m.wireSchedule.Next()
	now = deadline.Add(-time.Nanosecond)
	queued := deadline.Add(4 * step)
	link.now = func() time.Time { sample := now; now = queued; return sample }
	m.transmitManagedWire(f)
	link.now = func() time.Time { return now }
	now = queued.Add(step / 2)
	m.flushManagedWireQueue()
	if len(wire.tx) != 2 || !m.wireSchedule.Next().Equal(queued.Add(step)) {
		t.Fatal("frame charged before queue admission")
	}
}
