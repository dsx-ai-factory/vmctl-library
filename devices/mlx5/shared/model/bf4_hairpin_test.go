//go:build !connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func hairpinCreate(uid uint16, kind uint16, data, packets byte, umem bool) []byte {
	in := steeringRequest(uid, 272)
	layout := "sqc"
	if kind == 0x908 {
		layout = "rqc"
	}
	set(in[32:], layout, "hairpin", 1)
	set(in[80:], "wq", "log_hairpin_data_sz", uint64(data))
	set(in[80:], "wq", "log_hairpin_num_packets", uint64(packets))
	if umem {
		set(in[80:], "wq", "dbr_umem_valid", 1)
		set(in[80:], "wq", "wq_umem_valid", 1)
	}
	return in
}
func hairpinTransition(m *Model, uid uint16, kind uint16, id uint32, old, next byte, peer uint32) []byte {
	in := steeringRequest(uid, 272)
	binary.BigEndian.PutUint32(in[8:], id)
	in[8] |= old << 4
	layout, name := "sqc", "hairpin_peer_rq"
	if kind == 0x908 {
		layout, name = "rqc", "hairpin_peer_sq"
	}
	set(in[32:], layout, "state", uint64(next))
	if next == 1 {
		set(in[32:], layout, name, uint64(peer))
		set(in[32:], layout, "hairpin_peer_vhca", get(m.caps[:], "cmd_hca_cap", "vhca_id"))
	}
	return in
}
func makeHairpinPair(t *testing.T, m *Model, uid uint16, data, packets byte) (uint32, uint32) {
	t.Helper()
	sq := mustCommand(t, m, 0x904, hairpinCreate(uid, 0x904, data, packets, true))
	rq := mustCommand(t, m, 0x908, hairpinCreate(uid, 0x908, data, packets, true))
	mustCommand(t, m, 0x905, hairpinTransition(m, uid, 0x904, sq, 0, 1, rq))
	mustCommand(t, m, 0x909, hairpinTransition(m, uid, 0x908, rq, 0, 1, sq))
	return sq, rq
}
func resourceIn(uid uint16, id uint32) []byte {
	in := steeringRequest(uid, 16)
	binary.BigEndian.PutUint32(in[8:], id)
	return in
}
func TestHairpinPeerOwnershipLifecycleAndMalformed(t *testing.T) {
	m, _ := bf4HWSManager(t)
	uid, other := steeringUID(t, m), steeringUID(t, m)
	sq := mustCommand(t, m, 0x904, hairpinCreate(uid, 0x904, 16, 10, false))
	rq := mustCommand(t, m, 0x908, hairpinCreate(uid, 0x908, 16, 10, true))
	foreign := mustCommand(t, m, 0x908, hairpinCreate(other, 0x908, 16, 10, false))
	ownerStatus(t, m, 0x905, hairpinTransition(m, uid, 0x904, sq, 0, 1, foreign), 16, 3)
	bad := hairpinTransition(m, uid, 0x904, sq, 0, 1, rq)
	set(bad[32:], "sqc", "hairpin_peer_vhca", 0xffff)
	ownerStatus(t, m, 0x905, bad, 16, 3)
	mustCommand(t, m, 0x905, hairpinTransition(m, uid, 0x904, sq, 0, 1, rq))
	if _, peer := m.hairpinPeer(m.objects[resourceKey{0x908, rq}]); peer != nil {
		t.Fatal("one-sided pair became active")
	}
	mustCommand(t, m, 0x909, hairpinTransition(m, uid, 0x908, rq, 0, 1, sq))
	// A second RQ cannot bind an already-ready SQ whose reciprocal RQ differs.
	if _, err := m.dispatchReceive(m.objects[resourceKey{0x908, rq}], ethernetFrame(), 0, 0, packetMatch(ethernetFrame()), 0); err != nil {
		t.Fatal(err)
	}
	anotherRQ := mustCommand(t, m, 0x908, hairpinCreate(uid, 0x908, 16, 10, false))
	ownerStatus(t, m, 0x909, hairpinTransition(m, uid, 0x908, anotherRQ, 0, 1, sq), 16, 3)
	if len(m.objects[resourceKey{0x904, sq}].hairpinPackets) != 1 || get(m.objects[resourceKey{0x908, anotherRQ}].context, "rqc", "state") != 0 {
		t.Fatal("failed contradictory binding changed pair/queue")
	}
	mustCommand(t, m, 0x90a, resourceIn(uid, anotherRQ))
	assertIncomingReference(t, m, resourceKey{0x904, sq})
	assertIncomingReference(t, m, resourceKey{0x908, rq})
	ownerStatus(t, m, 0x905, hairpinTransition(m, other, 0x904, sq, 1, 0, 0), 16, 5)
	mustCommand(t, m, 0x905, hairpinTransition(m, uid, 0x904, sq, 1, 0, 0))
	replacementRQ := mustCommand(t, m, 0x908, hairpinCreate(uid, 0x908, 16, 10, false))
	ownerStatus(t, m, 0x905, hairpinTransition(m, uid, 0x904, sq, 0, 1, replacementRQ), 16, 6)
	if get(m.objects[resourceKey{0x904, sq}].context, "sqc", "state") != 0 {
		t.Fatal("partial reset allowed conflicting rebind")
	}
	mustCommand(t, m, 0x909, hairpinTransition(m, uid, 0x908, rq, 1, 0, 0))
	mustCommand(t, m, 0x90a, resourceIn(uid, replacementRQ))
	mustCommand(t, m, 0x906, resourceIn(uid, sq))
	mustCommand(t, m, 0x90a, resourceIn(uid, rq))
	ownerStatus(t, m, 0x907, resourceIn(uid, sq), 272, 5)
	for _, patch := range []struct {
		at int
		v  byte
	}{{116, 0xda}, {117, 17}, {116, 0x40}, {112, 1}, {120, 1}, {88, 1}, {40, 1}} {
		in := hairpinCreate(uid, 0x904, 16, 10, false)
		in[patch.at] = patch.v
		ownerStatus(t, m, 0x904, in, 16, 3)
	}
}
func TestHairpinQueueBoundsResetAndCapabilities(t *testing.T) {
	for _, packets := range []byte{0, 10} {
		t.Run(string(rune('a'+packets)), func(t *testing.T) {
			m, _ := bf4HWSManager(t)
			uid := steeringUID(t, m)
			sq, rq := makeHairpinPair(t, m, uid, 10, packets)
			frame := make([]byte, 700)
			copy(frame, ethernetFrame())
			r := m.objects[resourceKey{0x908, rq}]
			s := m.objects[resourceKey{0x904, sq}]
			for range 2 {
				if _, err := m.dispatchReceive(r, frame, 0, 0, packetMatch(frame), 0); err != nil {
					t.Fatal(err)
				}
			}
			if len(s.hairpinPackets) != 1 || s.hairpinBytes != 700 {
				t.Fatal("packet or byte budget exceeded")
			}
			mustCommand(t, m, 0x905, hairpinTransition(m, uid, 0x904, sq, 1, 0, 0))
			if len(s.hairpinPackets) != 0 || s.hairpinBytes != 0 {
				t.Fatal("reset leaked device storage")
			}
			for _, w := range m.dispatchOwner().ready {
				if w.kind == workHairpin {
					t.Fatal("reset retained runnable work")
				}
			}
		})
	}
	m, _ := bf4HWSManager(t)
	uid, other := steeringUID(t, m), steeringUID(t, m)
	for _, kind := range []uint16{0x904, 0x908} {
		for range 64 {
			mustCommand(t, m, kind, hairpinCreate(uid, kind, 16, 10, true))
		}
		ownerStatus(t, m, kind, hairpinCreate(other, kind, 16, 10, true), 16, 0xf)
	}
	for _, mode := range []uint16{0, 1} {
		q := make([]byte, 16)
		binary.BigEndian.PutUint16(q[6:], mode)
		out := firmware(t, m, 0x100, q, 4112)
		for name, want := range map[string]uint64{"hairpin": 1, "log_max_hairpin_queues": 6, "log_max_hairpin_wq_data_sz": 16, "log_max_hairpin_num_packets": 10, "log_min_hairpin_wq_data_sz": 10} {
			if get(out[16:], "cmd_hca_cap", name) != want {
				t.Fatalf("cap%s", name)
			}
		}
	}
	m.resetResources()
	if len(m.objects) != 0 || len(m.ready) != 0 {
		t.Fatal("reset leaked hairpin objects/work")
	}
}
func assertIncomingReference(t *testing.T, m *Model, key resourceKey) {
	t.Helper()
	if life := m.resourceLife[key]; life == nil || life.incoming == 0 {
		t.Fatalf("missing incoming reference: %#v", key)
	}
}

func TestBF4HWSHairpinReceiveToWireWithoutDMA(t *testing.T) {
	m, mem, link, sq, rtc, stc, _, _ := nicHWSFixture(t)
	hpSQ, hpRQ := makeHairpinPair(t, m, 0, 16, 10)
	ti := make([]byte, 272)
	set(ti[32:], "tirc", "inline_rqn", uint64(hpRQ))
	tir := mustCommand(t, m, 0x900, ti)
	mustCommand(t, m, 0xa01, stcModify(0, stc, 1, 0x81, 3, tir))
	copySTC := stcModify(0, stc, 5, 5, 6, 0)
	binary.BigEndian.PutUint64(copySTC[48:], 0x3052000000500000)
	mustCommand(t, m, 0xa01, copySTC)
	frame := ethernetFrame()
	w := gtaWQE(sq, rtc, 0, false, frame)
	binary.BigEndian.PutUint32(w[20:], 3<<29)
	binary.BigEndian.PutUint32(w[32:], 5)
	clear(w[36:40])
	postGTA(t, m, mem, sq, w)
	match := packetMatch(frame)
	binary.BigEndian.PutUint32(match[232:], 0xfedcba98)
	rqn, tag, b, edited, result, err := m.steerPacketTagged(match, frame, 0, 0x123456)
	if err != nil || rqn != hpRQ || b != 0xfedcba98 {
		t.Fatalf("HWS hairpin lookup: rqn=%d b=%x err=%v", rqn, b, err)
	}
	if _, err = m.dispatchReceive(m.objects[resourceKey{0x908, hpRQ}], edited, tag, b, result, 0); err != nil {
		t.Fatal(err)
	}
	queued := m.objects[resourceKey{0x904, hpSQ}].hairpinPackets
	if len(queued) != 1 || queued[0].flowTag != 0x123456 || queued[0].registerB != 0xfedcba98 || binary.BigEndian.Uint32(queued[0].match[232:]) != 0xfedcba98 {
		t.Fatal("hairpin lost packet metadata")
	}
	writes, producer := len(mem.writes), m.cqs[1].producer
	mem.failRead, mem.failWrite = 0, 0
	if err = m.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	if len(link.tx) != 1 || !bytes.Equal(link.tx[0], frame) || len(mem.writes) != writes || m.cqs[1].producer != producer {
		t.Fatal("hairpin delivery used guest DMA/CQ or lost bytes")
	}
	// Bounded feedback through manager FDB -> manager NIC -> same hairpin.
	root, g := managedTable(t, m, 4, false, false)
	rule := managedRule(root, g, 0, 4, 0, 0, 4, 0, managerVport)
	mustCommand(t, m, 0x936, rule)
	m.managerC0Pass = true
	m.SetManagedLinks(&testLink{}, link)
	_, err = m.dispatchReceive(m.objects[resourceKey{0x908, hpRQ}], frame, tag, b, result, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err = m.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	if len(m.objects[resourceKey{0x904, hpSQ}].hairpinPackets) != 0 || len(link.tx) != 1 {
		t.Fatal("hairpin feedback escaped the hop bound")
	}
}
