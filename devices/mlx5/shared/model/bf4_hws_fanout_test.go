//go:build !connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestBF4HWSFDBReplicasIsolatePacketEdits(t *testing.T) {
	m, mem, link, uid, uar, sq, rtc, target, root, group := userEntryFixture(t)
	pd := get32(m.objects[resourceKey{0x904, sq}].context[48:], "wq", "pd")
	branches := make([]uint32, 16)
	index := uint16(0)
	post := func(w []byte) {
		t.Helper()
		binary.BigEndian.PutUint32(mem.data[0x30000:], m.cqs[1].producer)
		binary.BigEndian.PutUint16(w[1:], index)
		userPostGTA(t, m, mem, uar, sq, w)
		if mem.data[0x40000+int((m.cqs[1].producer-1)%4)*64+63]&0xf0 != 0 {
			t.Fatal("replica WQE failed")
		}
		index += 2
	}
	for i := range branches {
		direction := byte(0xa)
		if i == len(branches)-1 {
			direction = 0xb
		}
		in := rtcRequest(t, m, uid, direction)
		binary.BigEndian.PutUint32(in[32:], pd)
		si := hwsRequest(uid, hwsSTC, 0, 144)
		si[12], si[33] = 3, direction
		sid := mustCommand(t, m, 0xa00, si)
		binary.BigEndian.PutUint32(in[48:], sid)
		for j, pos := range []byte{0, 3, 5, 6, 7} {
			action := byte(0)
			if j == 1 {
				action = 0x86
			}
			mustCommand(t, m, 0xa01, stcModify(uid, sid, uint32(j), action, pos, 0))
		}
		if i == 0 {
			mustCommand(t, m, 0xa01, etherTypeSTC(uid, sid, 3, 0))
		}
		childRTC := mustCommand(t, m, 0xa00, in)
		branches[i] = graphTable(t, m, uid, 254, true)
		rx, tx := childRTC, uint32(0)
		if direction == 0xb {
			rx, tx = 0, childRTC
		}
		mustCommand(t, m, 0x93c, rtcBind(uid, branches[i], rx, tx))
		w := gtaWQE(sq, childRTC, 0, false, ethernetFrame())
		if i == 0 {
			binary.BigEndian.PutUint32(w[20:], 3<<29)
			clear(w[36:40])
			binary.BigEndian.PutUint32(w[92:], 0x9000)
		}
		post(w)
	}
	island, islandGroup := ownedTable(t, m, uid, 4, 254)
	rule := steeringRequest(uid, 832+16*8)
	rule[16] = 4
	binary.BigEndian.PutUint32(rule[20:], island)
	set(rule, "set_fte_in", "ignore_flow_level", 1)
	set(rule[64:], "flow_context", "group_id", uint64(islandGroup))
	set(rule[64:], "flow_context", "action", 4)
	set(rule[64:], "flow_context", "destination_list_size", 16)
	for i, id := range branches {
		binary.BigEndian.PutUint32(rule[832+i*8:], 1<<24|id)
	}
	mustCommand(t, m, 0x936, rule)
	sid := binary.BigEndian.Uint32(m.hwsLeaves[resourceKey{hwsRTC, rtc}].context[32:])
	mustCommand(t, m, 0xa01, stcModify(uid, sid, 1, 0x82, 3, island))
	mustCommand(t, m, 0xa01, etherTypeSTC(uid, sid, 5, 2))
	w := gtaWQE(sq, rtc, 0, false, ethernetFrame())
	binary.BigEndian.PutUint32(w[20:], 3<<29)
	binary.BigEndian.PutUint32(w[32:], 5)
	clear(w[36:40])
	binary.BigEndian.PutUint32(w[92:], 0x88b5)
	post(w)
	mustCommand(t, m, 0x936, entryJump(0, root, group, target))
	original := ethernetFrame()
	m.forwardManaged(hostVport, 0, original)
	if len(link.tx) != 16 {
		t.Fatalf("replicas=%d", len(link.tx))
	}
	for i, frame := range link.tx {
		want := uint16(0x88b5)
		if i == 0 {
			want = 0x9000
		}
		if binary.BigEndian.Uint16(frame[12:]) != want {
			t.Fatalf("replica %d inherited another branch's edit", i)
		}
	}
	if !bytes.Equal(original, ethernetFrame()) {
		t.Fatal("replication changed borrowed input")
	}
	// Direct VF-origin lookup must not acquire a replication RX override.
	match := packetMatch(original)
	set(match[64:], "fte_match_set_misc", "source_port", uint64(hostVport))
	packet := flowPacket{frame: original}
	m.forwardManagedTable(branches[0], match, &packet, 0)
	if len(link.tx) != 16 {
		t.Fatal("ordinary TX lookup used an RX-only replica rule")
	}
	// The final destination remains TX even for wire-origin input. Earlier
	// destinations receive an independent RX continuation in list order.
	set(match[64:], "fte_match_set_misc", "source_port", 0xffff)
	packet = flowPacket{frame: original, fdbRX: true}
	m.forwardManagedTable(island, match, &packet, 0)
	if len(link.tx) != 32 {
		t.Fatalf("wire-origin replicas=%d, want 16", len(link.tx)-16)
	}
	before := m.tables[island].entries[0]
	bad := bytes.Clone(rule)
	bad[7], bad[27] = 1, 4
	copy(bad[840:848], bad[832:840])
	ownerStatus(t, m, 0x936, bad, 16, 3)
	if m.tables[island].entries[0] != before {
		t.Fatal("invalid replica replacement published state")
	}
	for _, id := range branches {
		assertIncomingReference(t, m, resourceKey{0x930, id})
	}
}

func TestBF4HWSFDBReplicationCyclesShareTraversalBudget(t *testing.T) {
	m, _, wire, _, _, _ := gtaFixture(t)
	a, ag := ownedTable(t, m, 0, 4, 254)
	b, bg := ownedTable(t, m, 0, 4, 254)
	exit, eg := ownedTable(t, m, 0, 4, 254)
	mustCommand(t, m, 0x936, managedRule(exit, eg, 0, 4, 0, 0, 4, 0, uplinkVport))
	for _, edge := range [][4]uint32{{a, ag, b, exit}, {b, bg, a, exit}} {
		in := make([]byte, 848)
		in[16] = 4
		binary.BigEndian.PutUint32(in[20:], edge[0])
		set(in, "set_fte_in", "ignore_flow_level", 1)
		set(in[64:], "flow_context", "group_id", uint64(edge[1]))
		set(in[64:], "flow_context", "action", 4)
		set(in[64:], "flow_context", "destination_list_size", 2)
		binary.BigEndian.PutUint32(in[832:], 1<<24|edge[2])
		binary.BigEndian.PutUint32(in[840:], 1<<24|edge[3])
		mustCommand(t, m, 0x936, in)
	}
	gtaRoot(t, m, a)
	m.forwardManaged(hostVport, 0, ethernetFrame())
	if len(wire.tx) != 0 {
		t.Fatal("replication exceeded the shared traversal budget")
	}
}
