// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package model

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestHWSInnerSelectorMissPath(t *testing.T) {
	m, mem, link, uid, uar, sq, old, target, root, group := userEntryFixture(t)
	// Select only inner TTL, protocol and ports. Outer headers cannot cause
	// a miss, and a VLAN tag must not shift the selected transport fields.
	desc := hwsRequest(uid, hwsDefiner, 0, 144)
	desc[35], desc[50], desc[51] = 61, 19, 26
	for i := 18; i < 24; i++ {
		desc[16+96+i] = 0xff
	}
	id := mustCommand(t, m, 0xa00, desc)
	def := m.hwsLeaves[resourceKey{hwsDefiner, id}]
	req := hwsRequest(uid, hwsRTC, 0, 144)
	copy(req[16:], m.hwsLeaves[resourceKey{hwsRTC, old}].context[:])
	binary.BigEndian.PutUint32(req[44:], id)
	rtc := mustCommand(t, m, 0xa00, req)
	mustCommand(t, m, 0x93c, rtcBind(uid, target, 0, rtc))
	mustCommand(t, m, 0x936, entryJump(0, root, group, target))

	// A hit drops. A miss can reach the wire only through the fallback below.
	stc := binary.BigEndian.Uint32(req[48:])
	mustCommand(t, m, 0xa01, stcModify(uid, stc, 5, 0x83, 3, 0))
	inner := innerTuple(false, false, 17, 0xabcd1234)
	inner[22] = 62
	frame := vxlanFrame(inner, false, false)
	w := gtaWQE(sq, rtc, 0, false, frame)
	binary.BigEndian.PutUint32(w[24:], 5)
	clear(w[96:])
	key := [6]byte{62, 17, 0xab, 0xcd, 0x12, 0x34}
	copy(w[96+18:], key[:])
	userPostGTA(t, m, mem, uar, sq, w)
	fallback, fg := ownedTable(t, m, uid, 4, 0)
	rule := entryJump(uid, fallback, fg, 0)
	binary.BigEndian.PutUint32(rule[832:], 0xffff)
	mustCommand(t, m, 0x936, rule)

	frag := bytes.Clone(inner)
	binary.BigEndian.PutUint16(frag[20:], 0x2000) // First fragment still contains UDP ports.
	icmp := bytes.Clone(inner)
	icmp[23] = 1
	icmp[34], icmp[35] = 8, 0
	tagged := innerTuple(false, true, 17, 0xabcd1234)
	tagged[26] = 62
	geneve := bytes.Clone(frame)
	binary.BigEndian.PutUint16(geneve[36:], 6081)
	copy(geneve[42:46], []byte{0, 0, 0x65, 0x58}) // Ethernet payload, no options.
	for _, tc := range []struct {
		name   string
		packet []byte
		want   [6]byte
	}{
		{"plain", frame, key},
		{"fragment", vxlanFrame(frag, false, false), [6]byte{}},
		{"icmp", vxlanFrame(icmp, false, false), [6]byte{62, 1}},
		{"vlan", vxlanFrame(tagged, false, false), key},
		{"geneve", geneve, [6]byte{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var want [44]byte
			copy(want[18:], tc.want[:])
			for _, extract := range []func(*hwsLeaf, [512]byte, byte) ([44]byte, error){m.selectTagFormat, m.selectTagFormatLegacy} {
				got, err := extract(def, packetMatch(tc.packet), 4)
				if err != nil || got != want {
					t.Fatalf("tag %x, want %x, err %v", got, want, err)
				}
			}
			for _, next := range []uint32{0, fallback} {
				mustCommand(t, m, 0x93c, missModify(uid, target, 1, next, 0, 0))
				wantEnd := flowMiss
				if tc.want == key {
					wantEnd = flowDrop
				} else if next != 0 {
					wantEnd = flowHit
				}
				if _, _, end, err := m.walkFlowResult(root, packetMatch(tc.packet), nil); err != nil || end != wantEnd {
					t.Fatalf("miss target %d: termination %v, want %v, err %v", next, end, wantEnd, err)
				}
				before := len(link.tx)
				if _, err := m.forwardSwitch(switchPacket{source: 0, frame: tc.packet}); err != nil {
					t.Fatal(err)
				}
				sent := link.tx[before:]
				if wantEnd == flowHit {
					if len(sent) != 1 || !bytes.Equal(sent[0], tc.packet) {
						t.Fatalf("miss should forward unchanged via fallback, got %d frames", len(sent))
					}
				} else if len(sent) != 0 {
					t.Fatalf("unexpected forwarding with miss target %d", next)
				}
			}
		})
	}
}
