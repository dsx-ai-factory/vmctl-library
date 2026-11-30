// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	portqos "github.com/NVIDIA/vmctl/devices/mlx5/shared/qos"
	"github.com/NVIDIA/vmctl/pkg/device"
	"testing"
	"time"
)

func TestPhysicalPIPGPortLatchAndWire(t *testing.T) {
	m, _ := newTestModel(t)
	m.enabled, m.initialized, m.embedded, m.eswitchManager = true, true, true, true
	m.port.admin, m.port.uplinkAdmin = 1, 2
	wire := &testLink{}
	link := m.PhysicalPacketLink(wire).(*physicalLink)
	now := time.Unix(1, 0)
	link.now = func() time.Time { return now }
	p := make([]byte, 8)
	p[1] = 1
	binary.BigEndian.PutUint32(p[4:], 25<<2)
	if m.AccessManagementRegister(portqos.PIPG, true, p) != 0 || m.portQoS.IPGOperational != 3 {
		t.Fatal("admin write latched early")
	}
	frame := make([]byte, 60)
	if link.TransmitResult(frame) != device.SendQueued || link.TransmitResult(frame) != device.SendFull || len(wire.tx) != 1 {
		t.Fatal("aggregate timing not enforced")
	}
	if m.wireSchedule.Next().Sub(now) != 672*time.Nanosecond {
		t.Fatal("default gap")
	}
	// Actual uplink admin commands latch on physical down/up, not vport changes.
	in, out := make([]byte, 16), make([]byte, 16)
	binary.BigEndian.PutUint16(in[6:], 2)
	if err := m.localESWState(0x751, in, out); err != nil || out[0] != 0 || m.wireUp {
		t.Fatal("uplink down", err, out)
	}
	if link.TransmitResult(frame) != device.SendDisconnected {
		t.Fatal("sent while port down")
	}
	in[15] = 2 << 4
	if err := m.localESWState(0x751, in, out); err != nil || out[0] != 0 || m.portQoS.IPGOperational != 25 {
		t.Fatal("uplink negotiation", err, out)
	}
	if !link.TryTransmit(frame) || m.wireSchedule.Next().Sub(now) != 1376*time.Nanosecond {
		t.Fatal("gap missing after negotiation")
	}
	p = make([]byte, 8)
	p[1] = 1
	binary.BigEndian.PutUint32(p[4:], 26<<2)
	if m.AccessManagementRegister(portqos.PIPG, true, p) != 0 {
		t.Fatal("second admin write")
	}
	m.port.vportAdmin = 0
	if err := m.notifyPortChange(false); err != nil {
		t.Fatal(err)
	}
	if m.portQoS.IPGOperational != 25 {
		t.Fatal("vport change negotiated physical link")
	}
	now = m.wireSchedule.Next()
	wire.blocked = true
	if link.TryTransmit(frame) || !m.wireSchedule.Ready(now) {
		t.Fatal("rejected send charged time")
	}
	wire.blocked = false
	if !link.TryTransmit(frame) {
		t.Fatal("retry failed")
	}
	m.Reset()
	if m.portQoS.IPGAdmin != 3 || m.portQoS.IPGOperational != 3 || !m.wireSchedule.Ready(time.Time{}) {
		t.Fatal("reset retained configuration/debt")
	}
}
func TestPIPGRejectsUnprivilegedFunctions(t *testing.T) {
	for _, kind := range []string{"host", "nonmanager", "vf", "sf"} {
		m, _ := newTestModel(t)
		m.enabled, m.initialized, m.embedded, m.eswitchManager = true, true, true, true
		switch kind {
		case "host":
			m.embedded = false
		case "nonmanager":
			m.eswitchManager = false
		case "vf":
			m.parent = &Model{}
		case "sf":
			m.sf = &subfunction{}
		}
		p := make([]byte, 8)
		p[1] = 1
		binary.BigEndian.PutUint32(p[4:], 25<<2)
		if m.AccessManagementRegister(portqos.PIPG, true, p) == 0 || m.portQoS.IPGAdmin != 3 {
			t.Fatal("unauthorized PIPG", kind)
		}
	}
}
