//go:build !connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"testing"
)

func metadataAlloc(offset, length byte, data uint32) []byte {
	in := make([]byte, 24)
	in[12], in[15] = 4, 1
	binary.BigEndian.PutUint16(in[16:], 0x1051)
	in[18], in[19] = offset, length
	binary.BigEndian.PutUint32(in[20:], data)
	return in
}
func TestMetadataHeaderValidation(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func([]byte)
	}{
		{"unsupported action", func(in []byte) { in[16] = 0x20 }},
		{"unsupported B SET", func(in []byte) { in[17] = 0x50 }},
		{"reserved offset bits", func(in []byte) { in[18] |= 0x80 }},
		{"reserved length bits", func(in []byte) { in[19] |= 0x80 }},
		{"overflow", func(in []byte) { in[18] = 17 }},
		{"egress not supported", func(in []byte) { in[12] = 2 }},
		{"empty actions", func(in []byte) { in[15] = 0 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, _ := bf4HWSManager(t)
			in := metadataAlloc(16, 16, 3)
			tc.edit(in)
			if out := firmware(t, m, 0x940, in, 16); out[0] != 3 {
				t.Fatalf("status=%x", out[0])
			}
			if len(m.modifyHeaders) != 0 {
				t.Fatal("invalid allocation mutated state")
			}
		})
	}
	m, _ := bf4HWSManager(t)
	for range modifyHeaderLimit {
		mustCommand(t, m, 0x940, metadataAlloc(0, 0, 0x12345678))
	}
	if out := firmware(t, m, 0x940, metadataAlloc(0, 0, 1), 16); out[0] != 0xf {
		t.Fatalf("exhaustion=%x", out[0])
	}
	match := [512]byte{}
	m.modifyHeaders[1].actions[0].apply(&match)
	if binary.BigEndian.Uint32(match[236:]) != 0x12345678 {
		t.Fatal("zero length did not encode 32 bits")
	}
	uid := mustCommand(t, m, 0xa04, make([]byte, 64))
	in := metadataAlloc(0, 0, 1)
	in[12] = 3
	binary.BigEndian.PutUint16(in[2:], uint16(uid))
	if out := firmware(t, m, 0x940, in, 16); out[0] != 3 {
		t.Fatalf("userspace ingress header accepted: %x", out[0])
	}
}
func TestMetadataHeaderResetAndTeardown(t *testing.T) {
	m, _ := bf4HWSManager(t)
	mustCommand(t, m, 0x940, metadataAlloc(0, 0, 1))
	if out := firmware(t, m, 0x103, make([]byte, 16), 16); out[0] != 6 {
		t.Fatalf("teardown ignored live modify-header context: %x", out[0])
	}
	m.Reset()
	if len(m.modifyHeaders) != 0 {
		t.Fatal("reset retained modify-header contexts")
	}
}
func TestMetadataHeaderOrderedActionsAndAtomicValidation(t *testing.T) {
	m, _ := bf4HWSManager(t)
	in := append(metadataAlloc(0, 0, 0xabcdef01), metadataAlloc(8, 8, 0x12)[16:]...)
	in[15] = 2
	id := mustCommand(t, m, 0x940, in)
	match := [512]byte{}
	for _, a := range m.modifyHeaders[id].actions {
		a.apply(&match)
	}
	if got := binary.BigEndian.Uint32(match[236:]); got != 0xabcd1201 {
		t.Fatalf("ordered partial writes=%08x", got)
	}
	in[24] = 0x20
	if out := firmware(t, m, 0x940, in, 16); out[0] != 3 {
		t.Fatalf("invalid second action=%x", out[0])
	}
	if len(m.modifyHeaders) != 1 {
		t.Fatal("partially validated action list allocated an object")
	}
}

func TestBF4FirmwareMetadataOwnershipAndTXRegisterA(t *testing.T) {
	m, _ := bf4HWSManager(t)
	uid, other := steeringUID(t, m), steeringUID(t, m)
	in := steeringRequest(uid, 40)
	in[12], in[15] = 1, 3
	// SET C2, COPY C2->C5, COPY SEND register A->C1.
	binary.BigEndian.PutUint64(in[16:], 0x1053000012345678)
	binary.BigEndian.PutUint64(in[24:], 0x3053000000560000)
	binary.BigEndian.PutUint64(in[32:], 0x3049000000520000)
	header := mustCommand(t, m, 0x940, in)
	table, group := ownedTable(t, m, uid, 1, 1)
	rule := steeringRequest(uid, 832)
	rule[16] = 1
	binary.BigEndian.PutUint32(rule[20:], table)
	set(rule[64:], "flow_context", "group_id", uint64(group))
	set(rule[64:], "flow_context", "action", 0x41)
	set(rule[64:], "flow_context", "modify_header_id", uint64(header))
	mustCommand(t, m, 0x936, rule)
	packet := flowPacket{frame: ethernetFrame(), registerA: 0x98765432}
	_, match, end, err := m.walkPacketFlowResult(table, packetMatch(packet.frame), nil, &packet)
	if err != nil || end != flowHit || binary.BigEndian.Uint32(match[216:]) != 0x12345678 || binary.BigEndian.Uint32(match[232:]) != 0x98765432 {
		t.Fatalf("metadata TX sequence failed: end=%v err=%v", end, err)
	}
	free := steeringRequest(other, 16)
	binary.BigEndian.PutUint32(free[8:], header)
	ownerStatus(t, m, 0x941, free, 16, 3)
	binary.BigEndian.PutUint16(free[2:], uid)
	ownerStatus(t, m, 0x941, free, 16, 6)
	destroyUID := make([]byte, 16)
	binary.BigEndian.PutUint16(destroyUID[10:], uid)
	ownerStatus(t, m, 0xa06, destroyUID, 16, 6)
	del := steeringRequest(uid, 64)
	del[16] = 1
	binary.BigEndian.PutUint32(del[20:], table)
	mustCommand(t, m, 0x938, del)
	mustCommand(t, m, 0x941, free)
	// Header kind is authoritative; using an RX context in TX fails atomically.
	in[12] = 0
	binary.BigEndian.PutUint64(in[32:], 0x10560000ffffffff)
	rxHeader := mustCommand(t, m, 0x940, in)
	set(rule[64:], "flow_context", "modify_header_id", uint64(rxHeader))
	ownerStatus(t, m, 0x936, rule, 16, 3)
	if len(m.tables[table].entries) != 0 {
		t.Fatal("rejected domain binding published a rule")
	}
}
