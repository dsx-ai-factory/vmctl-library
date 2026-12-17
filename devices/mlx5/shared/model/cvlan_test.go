// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/NVIDIA/vmctl/devices/mlx5/shared/limits"
)

func cvlanRequest(mask uint32, flags byte, tci uint16) []byte {
	in := make([]byte, 272)
	in[8] = 0x80
	in[16] = flags
	binary.BigEndian.PutUint32(in[12:16], mask)
	binary.BigEndian.PutUint16(in[26:28], tci)
	return in
}
func TestHostCVLANCommandsAndLifetime(t *testing.T) {
	m, _, _, _ := managedFixture(t)
	mustCommand(t, m, 0x753, cvlanRequest(0xa, 9, 0xb123))
	query := make([]byte, 16)
	query[8] = 0x80
	check := func(flags byte, tci uint16) {
		t.Helper()
		out := firmware(t, m, 0x752, query, 272)
		if out[0] != 0 || out[16] != flags || binary.BigEndian.Uint16(out[26:28]) != tci {
			t.Fatal("context", out)
		}
	}
	check(9, 0xb123)
	mustCommand(t, m, 0x753, cvlanRequest(2, 0, 0))
	check(1, 0xb123)
	mustCommand(t, m, 0x753, cvlanRequest(2, 8, 0))
	check(9, 0xb123)
	m.setHostGate(false)
	m.remoteVportPresent = false
	check(9, 0xb123)
	original := m.hostCVLAN
	mustCommand(t, m, 0x753, cvlanRequest(0x10, 0, 0))
	if m.hostCVLAN != original {
		t.Fatal("zero metadata pass changed CVLAN")
	}
	for _, in := range [][]byte{cvlanRequest(0, 0, 0), cvlanRequest(8, 2, 0), cvlanRequest(8, 3, 0), cvlanRequest(8, 1, 0xfff), cvlanRequest(8, 0, 1), cvlanRequest(2, 8, 1), cvlanRequest(0xa, 0x10, 0)} {
		if firmware(t, m, 0x753, in, 16)[0] != 3 || m.hostCVLAN != original {
			t.Fatal("unsupported write changed policy")
		}
	}
	for _, port := range []uint16{1, managerVport, uplinkVport} {
		in := cvlanRequest(0xa, 9, 7)
		binary.BigEndian.PutUint16(in[10:], port)
		if firmware(t, m, 0x753, in, 16)[0] != 3 || m.hostCVLAN != original {
			t.Fatal("foreign vport write")
		}
	}
	m.userContexts[7] = true
	in := cvlanRequest(0xa, 9, 7)
	in[3] = 7
	if firmware(t, m, 0x753, in, 16)[0] == 0 || m.hostCVLAN != original {
		t.Fatal("DEVX write")
	}
	query[3] = 7
	check(9, 0xb123)
	mustCommand(t, m, 0x753, cvlanRequest(8, 0, 0))
	check(8, 0)
	m.Reset()
	m.initialized = true
	query[3] = 0
	check(0, 0)
	m.embedded = false
	if firmware(t, m, 0x753, cvlanRequest(0xa, 9, 7), 16)[0] == 0 {
		t.Fatal("host gained authority")
	}
}
func TestCVLANLegacyBytesAndBounds(t *testing.T) {
	m, _, host, wire := managedFixture(t)
	plain := ethernetFrame()
	original := bytes.Clone(plain)
	mustCommand(t, m, 0x753, cvlanRequest(0xa, 9, 0xb123))
	host.rx = append(host.rx, plain)
	m.ForwardManaged()
	// Context CFI=1, PCP=3, VID=0x123 becomes Ethernet TCI 0x7123.
	tagged := append(bytes.Clone(plain[:12]), 0x81, 0, 0x71, 0x23)
	tagged = append(tagged, plain[12:]...)
	if len(wire.tx) != 1 || !bytes.Equal(wire.tx[0], tagged) || !bytes.Equal(plain, original) {
		t.Fatal("insert bytes/source ownership")
	}
	wire.rx = append(wire.rx, bytes.Clone(tagged))
	m.ForwardManaged()
	if len(host.tx) != 1 || !bytes.Equal(host.tx[0], plain) {
		t.Fatal("strip bytes")
	}
	// Insert-if-absent preserves an existing customer's TCI rather than enforcing membership.
	existing := bytes.Clone(tagged)
	existing[15] = 0x45
	host.rx = append(host.rx, existing)
	m.ForwardManaged()
	if !bytes.Equal(wire.tx[1], existing) {
		t.Fatal("overwrote existing tag")
	}
	malformed := [][]byte{make([]byte, 13), tagged[:17], append(bytes.Clone(tagged), make([]byte, limits.MaxFrame)...)}
	stag := bytes.Clone(tagged)
	stag[12], stag[13] = 0x88, 0xa8
	malformed = append(malformed, stag)
	nested := bytes.Clone(tagged)
	nested[16], nested[17] = 0x81, 0
	malformed = append(malformed, nested)
	for _, frame := range malformed {
		if _, ok := m.hostCVLAN.transmit(frame); ok {
			t.Fatal("invalid/QinQ TX accepted")
		}
		if _, ok := m.hostCVLAN.receive(frame); ok {
			t.Fatal("invalid/QinQ RX accepted")
		}
	}
	if out, ok := m.hostCVLAN.transmit(make([]byte, limits.MaxFrame-4)); !ok || len(out) != limits.MaxFrame {
		t.Fatal("maximum insert")
	}
	if _, ok := m.hostCVLAN.transmit(make([]byte, limits.MaxFrame-3)); ok {
		t.Fatal("oversize insert")
	}
	mustCommand(t, m, 0x753, cvlanRequest(0xa, 0, 0))
	host.rx = append(host.rx, bytes.Clone(plain))
	wire.rx = append(wire.rx, bytes.Clone(tagged))
	m.ForwardManaged()
	if !bytes.Equal(wire.tx[2], plain) || !bytes.Equal(host.tx[1], tagged) {
		t.Fatal("clear policy failed")
	}
}
func TestCVLANInsertedBeforeFDBMatch(t *testing.T) {
	m, _, host, wire := managedFixture(t)
	in := make([]byte, 64)
	in[16] = 4
	in[27] = 3
	table := mustCommand(t, m, 0x930, in)
	in = make([]byte, 1024)
	in[16] = 4
	in[63] = 1
	binary.BigEndian.PutUint32(in[20:], table)
	binary.BigEndian.PutUint32(in[36:], 7)
	mask := section(in, "create_flow_group_in", "match_criteria")
	set(mask, "fte_match_set_lyr_2_4", "cvlan_tag", 1)
	set(mask, "fte_match_set_lyr_2_4", "first_vid", 0xfff)
	group := mustCommand(t, m, 0x933, in)
	root := make([]byte, 64)
	root[16] = 4
	binary.BigEndian.PutUint32(root[20:], table)
	mustCommand(t, m, 0x92f, root)
	rule := managedRule(table, group, 0, 4, 0, 0, 4, 0, uplinkVport)
	match := section(rule[64:], "flow_context", "match_value")
	set(match, "fte_match_set_lyr_2_4", "cvlan_tag", 1)
	set(match, "fte_match_set_lyr_2_4", "first_vid", 7)
	mustCommand(t, m, 0x936, rule)
	frame := ethernetFrame()
	host.rx = append(host.rx, bytes.Clone(frame))
	m.ForwardManaged()
	if len(wire.tx) != 0 {
		t.Fatal("untagged matched VLAN rule")
	}
	mustCommand(t, m, 0x753, cvlanRequest(8, 1, 7))
	host.rx = append(host.rx, bytes.Clone(frame))
	m.ForwardManaged()
	if len(wire.tx) != 1 || binary.BigEndian.Uint16(wire.tx[0][14:16]) != 7 {
		t.Fatal("insert not visible to FDB")
	}
	m.setHostGate(false)
	host.rx = append(host.rx, bytes.Clone(frame))
	m.ForwardManaged()
	if len(wire.tx) != 1 {
		t.Fatal("policy bypassed HCA gate")
	}
}
