// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"github.com/NVIDIA/vmctl/pkg/device"
)

// SFs share the parent's DMA callback owner, not the separately attached host's
// memory. Packets enter the manager's existing bounded FDB execution path.
type sfPacketLink struct {
	parent   *Model
	function uint16
}

func (l *sfPacketLink) TryReceive() ([]byte, bool) { return nil, false }
func (l *sfPacketLink) TryTransmit(frame []byte) bool {
	return l.TransmitResult(frame) == device.SendQueued
}
func (l *sfPacketLink) TransmitResult(frame []byte) device.SendResult {
	sf := l.parent.sfFor(l.function)
	if sf == nil || sf.Value != sfInUse || !sf.model.linkUp() {
		return device.SendDisconnected
	}
	l.parent.forwardManaged(l.function, 0, frame)
	return device.SendQueued
}
func (l *sfPacketLink) Discard() {}

func (m *Model) sfReferenced(function uint16) bool {
	if m.stcReferencesVport(function) {
		return true
	}
	references := func(e *flowEntry) bool { return e != nil && e.kind == 0 && e.destination == uint32(function) }
	for _, t := range m.tables {
		if t.kind == 3 && t.vport == function {
			return true
		}
		for _, e := range t.entries {
			if references(e) {
				return true
			}
		}
	}
	for _, leaf := range m.hwsLeaves {
		for _, e := range leaf.entries {
			if references(&e.flow) {
				return true
			}
		}
		for _, e := range leaf.indexed {
			if references(&e.flow) {
				return true
			}
		}
	}
	return false
}
func (m *Model) remoteSFCapabilities(in, out []byte) bool {
	if !m.sfSupported || in[8] != 0x80 || in[9] != 0 {
		return false
	}
	sf := m.sfFor(binary.BigEndian.Uint16(in[10:12]))
	if sf == nil {
		return false
	}
	if len(in) != 16 || !allZero(in[2:6]) || !allZero(in[12:]) {
		m.resourceFailure(out, 3)
		return true
	}
	if sf.model == nil {
		m.resourceFailure(out, 5)
		return true
	}
	request := bytes.Clone(in)
	clear(request[8:12])
	sf.model.querySFCaps(request, out)
	return true
}
func (m *Model) querySFCaps(in, out []byte) {
	modifier := binary.BigEndian.Uint16(in[6:8])
	switch modifier >> 1 {
	case 0:
		caps := m.caps
		if modifier&1 == 0 {
			caps = m.maximumCaps()
		}
		copy(out[16:], caps[:])
	case 0x20:
		caps := m.general2Caps()
		copy(out[16:], caps[:])
	default:
		m.resourceFailure(out, 2)
	}
}

func (m *Model) remoteSFVport(op uint16, in, out []byte) (bool, error) {
	if !m.sfSupported || in[8] != 0x80 || in[9] != 0 {
		return false, nil
	}
	sf := m.sfFor(binary.BigEndian.Uint16(in[10:12]))
	if sf == nil {
		return false, nil
	}
	if sf.model == nil {
		m.resourceFailure(out, 5)
		return true, nil
	}
	request := bytes.Clone(in)
	clear(request[6:12])
	return true, sf.model.portCommand(op, request, out)
}
