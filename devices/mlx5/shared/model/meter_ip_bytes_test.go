// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package model

import (
	"encoding/binary"
	"testing"
	"time"
)

func meterIPv4Frame(length, padding int) []byte {
	f := make([]byte, 14+length+padding)
	binary.BigEndian.PutUint16(f[12:14], 0x0800)
	f[14] = 0x45
	binary.BigEndian.PutUint16(f[16:18], uint16(length))
	return f
}

func TestMeterIPBytesExcludeL2AndPadding(t *testing.T) {
	f := meterIPv4Frame(64, 100)
	if got := meterIPBytes(f); got != 64 {
		t.Fatalf("padded IPv4 cost=%d", got)
	}
	// Fragments still charge their own IP length, without requiring TCP/UDP.
	f[20], f[21] = 0x20, 0
	if got := meterIPBytes(f); got != 64 {
		t.Fatalf("fragment cost=%d", got)
	}
	for _, proto := range []uint16{0x8100, 0x88a8} {
		tagged := make([]byte, len(f)+4)
		copy(tagged, f[:12])
		binary.BigEndian.PutUint16(tagged[12:14], proto)
		copy(tagged[16:], f[12:])
		if got := meterIPBytes(tagged); got != 64 {
			t.Fatalf("VLAN %x cost=%d", proto, got)
		}
	}
	v6 := make([]byte, 14+40+24+100)
	binary.BigEndian.PutUint16(v6[12:14], 0x86dd)
	v6[14] = 0x60
	binary.BigEndian.PutUint16(v6[18:20], 24)
	if got := meterIPBytes(v6); got != 64 {
		t.Fatalf("padded IPv6 cost=%d", got)
	}
	for _, invalid := range [][]byte{f[:30], append([]byte(nil), f...)} {
		if len(invalid) > 30 {
			binary.BigEndian.PutUint16(invalid[16:18], 65535)
		}
		if got := meterIPBytes(invalid); got != len(invalid) {
			t.Fatalf("invalid length received a free or partial charge: %d", got)
		}
	}
}

func TestMeterIPByteASOAndAccounting(t *testing.T) {
	for _, slot := range []byte{0, 1} {
		m, mem, _, uid, uar, sqn, _, _, _, _ := userEntryFixture(t)
		sq := m.objects[resourceKey{0x904, sqn}]
		pd := get32(sq.context[48:], "wq", "pd")
		id := mustCommand(t, m, 0xa00, ownedMeterRequest(uid, pd, 0))
		w := ownedMeterWQE(sqn, id, 0)
		w[64+32*int(slot)] = 0xa0
		userPostGTA(t, m, mem, uar, sqn, w)
		if sq.consumer != 2 || getField(sq.context, sqcState) != 1 || mem.data[0x4003f]>>4 != 0 {
			t.Fatal("IP-byte ASO did not complete on a ready SQ")
		}
		now := time.Unix(1, 0)
		frame := meterIPv4Frame(64, 100)
		color := func(index byte, publish bool) uint32 {
			evaluation := flowEvaluation{now: now, octets: uint64(len(frame))}
			effects := flowWalkEffects{applyMeters: true, evaluation: &evaluation}
			var match [512]byte
			effects.apply(m, &flowEntry{meter: &meterAction{id: id, index: index, register: 5}}, &match, &flowPacket{frame: frame})
			if publish {
				evaluation.commit()
			} else {
				evaluation.discard()
			}
			return binary.BigEndian.Uint32(match[216:220])
		}
		if color(slot, false) != 2 || color(slot, true) != 2 || color(slot, true) != 2 || color(slot, true) != 0 {
			t.Fatal("128-byte bucket must admit two 64-byte IP packets; speculation must not consume credit")
		}
		if color(1-slot, true) != 2 || color(1-slot, true) != 0 {
			t.Fatal("other slot must retain independent 128-byte-per-packet accounting")
		}
		userPostGTA(t, m, mem, uar, sqn, ownedMeterWQE(sqn, id, 2))
		if color(slot, true) != 2 || color(slot, true) != 0 {
			t.Fatal("ASO mode update must reset credit and restore packet charging")
		}
	}
}

func TestMeterIPByteASORejectsInvalidProfilesAndOwnership(t *testing.T) {
	m, _, _, uid, _, sqn, _, _, _, _ := userEntryFixture(t)
	sq := m.objects[resourceKey{0x904, sqn}]
	pd := get32(sq.context[48:], "wq", "pd")
	id := mustCommand(t, m, 0xa00, ownedMeterRequest(uid, pd, 0))
	for _, bad := range []string{"mode", "reserved", "dual-bucket", "exponent", "owner", "pd"} {
		t.Run(bad, func(t *testing.T) {
			w := ownedMeterWQE(sqn, id, 0)
			w[64] = 0xa0
			object := m.meters[id]
			before := object.data
			switch bad {
			case "mode":
				w[64] = 0xa2
			case "reserved":
				w[65] = 1
			case "dual-bucket":
				w[80] = 1
			case "exponent":
				w[72] = 32
			case "owner":
				object.owner++
				defer func() { object.owner-- }()
			case "pd":
				object.pd++
				defer func() { object.pd-- }()
			}
			commit, valid := m.prepareMeterASO(sq, w)
			if valid || commit != nil || object.data != before {
				t.Fatal("invalid or unauthorized ASO changed meter state")
			}
		})
	}
}
