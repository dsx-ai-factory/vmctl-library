//go:build connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// Register contents are packet metadata, not implicit destination ownership.
// Exercise the driver STC/GTA path so Jump to uplink stays local without an owner.
func TestCX9JumpUplinkIgnoresPlaneRegisterHeuristics(t *testing.T) {
	for plane := uint8(0); plane < 4; plane++ {
		m, mem, wire, sq, rtc, table := gtaFixture(t)
		gtaRoot(t, m, table)
		frame := ethernetFrame()
		postGTA(t, m, mem, sq, gtaWQE(sq, rtc, 0, false, frame))
		m.plane = plane
		count := 0
		for _, c0 := range []uint32{0x00020001, 0x00420001, uint32(plane)<<28 | 0x00420001} {
			for _, c1 := range []uint32{0x13e00, 0x13590, 0x13aa0, 0x13130, 0xffffffff} {
				match, _, _ := m.ingressMatch(hostVport, 0, frame)
				binary.BigEndian.PutUint32(match[232:236], c1)
				binary.BigEndian.PutUint32(match[236:240], c0)
				packet := &flowPacket{frame: frame}
				hit, next, end, err := m.walkPacketFlowResult(table, match, nil, packet)
				if err != nil || end != flowHit || hit == nil || hit.destination != uplinkVport {
					t.Fatalf("plane %d: missing uplink action: %v %v", plane, end, err)
				}
				m.deliverManagedFlow(hit, next, packet, 0)
				count++
				if len(wire.tx) != count || !bytes.Equal(wire.tx[count-1], frame) {
					t.Fatalf("plane %d C0=%08x C1=%08x: register metadata changed local output", plane, c0, c1)
				}
			}
		}
	}
}
