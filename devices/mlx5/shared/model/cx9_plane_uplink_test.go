//go:build connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0
package model

import (
	"bytes"
	"encoding/binary"
	"github.com/NVIDIA/vmctl/pkg/device"
	"testing"
)

func TestCX9JumpUplinkC1Planes(t *testing.T) {
	m, mem, wire, sq, rtc, table := gtaFixture(t)
	gtaRoot(t, m, table)
	frame := ethernetFrame()
	postGTA(t, m, mem, sq, gtaWQE(sq, rtc, 0, false, frame))
	var outputs [4][][]byte
	m.SetPlaneUplink(func(plane uint8, frame []byte) device.SendResult {
		outputs[plane] = append(outputs[plane], bytes.Clone(frame))
		return device.SendQueued
	})
	// Captured C1 values plus other observed hash buckets for the same planes.
	for _, c1 := range []uint32{0x13e00, 0x13590, 0x13aa0, 0x13130, 0x40, 0xd0, 0xe0, 0x70} {
		match, _, _ := m.ingressMatch(hostVport, 0, frame)
		binary.BigEndian.PutUint32(match[232:236], c1)
		packet := &flowPacket{frame: frame}
		hit, next, end, err := m.walkPacketFlowResult(table, match, nil, packet)
		if err != nil || end != flowHit || hit == nil || !hit.jumpUplink {
			t.Fatalf("missing uplink action: %v %v", end, err)
		}
		m.deliverManagedFlow(hit, next, packet, 0)
	}
	if len(wire.tx) != 2 {
		t.Fatalf("local wire packets=%d", len(wire.tx))
	}
	for plane := 1; plane < 4; plane++ {
		if len(outputs[plane]) != 2 || !bytes.Equal(outputs[plane][0], frame) {
			t.Fatalf("plane %d: %v", plane, outputs[plane])
		}
	}
	// A disconnected selected plane cannot silently fall back to plane zero.
	m.SetPlaneUplink(func(uint8, []byte) device.SendResult { return device.SendDisconnected })
	var match [512]byte
	binary.BigEndian.PutUint32(match[232:236], 0x13130)
	m.deliverManagedFlow(&flowEntry{action: 4, destination: uplinkVport, jumpUplink: true}, match, &flowPacket{frame: frame}, 0)
	if len(wire.tx) != 2 {
		t.Fatal("missing sibling fell back to local wire")
	}
	// Ordinary vport output must not interpret C1 as a plane selector.
	m.deliverManagedFlow(&flowEntry{action: 4, destination: uplinkVport}, match, &flowPacket{frame: frame}, 0)
	if len(wire.tx) != 3 {
		t.Fatal("ordinary vport changed")
	}
}
