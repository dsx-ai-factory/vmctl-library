// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	portqos "github.com/NVIDIA/vmctl/devices/mlx5/shared/qos"
	"github.com/NVIDIA/vmctl/pkg/device"
	"time"
)

// PhysicalPacketLink is installed only on the native Ethernet uplink, not on
// host/ECPF peer links or local loopback. All egress users share its port debt.
func (m *Model) PhysicalPacketLink(link PacketLink) PacketLink {
	m.wireAttached = link != nil
	m.syncPhysicalPort()
	if link == nil {
		return nil
	}
	return &physicalLink{m: m, link: link, now: time.Now}
}

type physicalLink struct {
	m    *Model
	link PacketLink
	now  func() time.Time
}

func (m *Model) syncPhysicalPort() {
	up := m.wireAttached && m.port.admin == 1 && (!m.embedded || m.port.uplinkAdmin != 0)
	if up != m.wireUp {
		m.wireUp = up
		if !up {
			m.discardManagedWireQueue()
		}
		m.wireSchedule.Reset()
		if m.wireRetry != nil {
			m.wireRetry.Stop()
			m.wireRetry = nil
		}
		if up {
			m.portQoS.NegotiateIPG()
		}
	}
}
func (l *physicalLink) TryReceive() ([]byte, bool) { return l.link.TryReceive() }
func (l *physicalLink) TryTransmit(frame []byte) bool {
	return l.TransmitResult(frame) == device.SendQueued
}
func (l *physicalLink) TransmitResult(frame []byte) device.SendResult {
	result, _ := l.transmit(frame)
	return result
}

// transmit reports whether serialization blocked this attempt. A later clock
// sample can cross the deadline and misclassify the frame as a transport drop.
func (l *physicalLink) transmit(frame []byte) (device.SendResult, bool) {
	m := l.m
	m.syncPhysicalPort()
	if !m.wireUp {
		return device.SendDisconnected, false
	}
	now := l.now()
	if _, err := portqos.WireInterval(len(frame), m.portLineRateBPS(), m.portQoS.IPGBytes()); err != nil {
		return device.SendInvalid, false
	}
	result := device.SendFull
	accepted := m.wireSchedule.TryTransmit(now, len(frame), m.portLineRateBPS(), m.portQoS.IPGBytes(), func() bool {
		result = transmitResult(l.link, frame)
		return result == device.SendQueued
	})
	busy := !accepted && !m.wireSchedule.Ready(now)
	if accepted {
		if m.wireRetry != nil {
			m.wireRetry.Stop()
			m.wireRetry = nil
		}
	} else if busy && m.notifier != nil {
		if m.wireRetry != nil {
			m.wireRetry.Stop()
		}
		m.wireRetry = time.AfterFunc(m.wireSchedule.Next().Sub(now), m.notifier.Notify)
	}
	return result, busy
}
func (l *physicalLink) Discard() {
	if d, ok := l.link.(interface{ Discard() }); ok {
		d.Discard()
	}
}
func (l *physicalLink) SetReceiveReady(ready func() bool) {
	if d, ok := l.link.(interface{ SetReceiveReady(func() bool) }); ok {
		d.SetReceiveReady(ready)
	}
}
