// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestFDBLocalOwnerQualifiedDestination(t *testing.T) {
	m, _, host, wire := managedFixture(t)
	m.caps = m.maximumCaps()
	table, group := managedTable(t, m, 4, true, true)
	rule := managedRule(table, group, 0, 4, managerVport, 17, 4, 0, uplinkVport)
	// Exact destination trailer from stock SQ-to-uplink SET_FTE.
	copy(rule[832:], []byte{0, 0, 0xff, 0xff, 0x80, 0, 0, 2})
	mustCommand(t, m, 0x936, rule)
	frame := ethernetFrame()
	m.forwardManaged(managerVport, 18, frame)
	if len(wire.tx) != 0 {
		t.Fatal("source SQ match bypassed")
	}
	m.forwardManaged(managerVport, 17, frame)
	if len(wire.tx) != 1 || !bytes.Equal(wire.tx[0], frame) {
		t.Fatal("qualified uplink forwarding")
	}
	// Failed replacements must preserve the already installed rule.
	for _, trailer := range [][]byte{{0, 0, 0, 2}, {0x80, 0, 0, 1}, {0x80, 0, 0, 0}, {0x80, 0, 0, 3}, {0x81, 0, 0, 2}, {0x80, 1, 0, 2}} {
		bad := bytes.Clone(rule)
		bad[7] = 1
		copy(bad[836:], trailer)
		if firmware(t, m, 0x936, bad, 16)[0] != 3 {
			t.Fatal("foreign/reserved owner accepted", trailer)
		}
		m.forwardManaged(managerVport, 17, frame)
	}
	if len(wire.tx) != 7 {
		t.Fatal("invalid update changed existing rule")
	}
	// A local owner qualifier identifies the eswitch, not the destination host VHCA.
	toHost := bytes.Clone(rule)
	toHost[7] = 1
	binary.BigEndian.PutUint32(toHost[832:], hostVport)
	mustCommand(t, m, 0x936, toHost)
	m.forwardManaged(managerVport, 17, frame)
	if len(host.tx) != 1 || !bytes.Equal(host.tx[0], frame) {
		t.Fatal("qualified host forwarding")
	}
	m.setHostGate(false)
	m.forwardManaged(managerVport, 17, frame)
	if len(host.tx) != 1 {
		t.Fatal("owner qualifier bypassed host grant")
	}
	bad := bytes.Clone(rule)
	bad[7] = 1
	binary.BigEndian.PutUint32(bad[832:], 1)
	if firmware(t, m, 0x936, bad, 16)[0] != 3 {
		t.Fatal("unknown vport accepted")
	}
	m.userContexts[7] = true
	bad = bytes.Clone(rule)
	bad[3] = 7
	if firmware(t, m, 0x936, bad, 16)[0] != 3 {
		t.Fatal("DEVX gained FDB write access")
	}
}
