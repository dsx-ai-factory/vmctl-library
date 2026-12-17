// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestHWSVLANPopThroughGTAAndReceiveDMA(t *testing.T) {
	for _, tags := range []byte{1, 2} {
		m, mem, link, sqn, rtc, stc, _, _ := nicHWSFixture(t)
		in := stcModify(0, stc, 2, 8, 5, 0x70020000|uint32(tags)*2)
		in[32] = 2
		mustCommand(t, m, 0xa01, in)
		plain := ethernetFrame()
		frame := append(bytes.Clone(plain[:12]), 0x88, 0xa8, 0, 7)
		if tags == 2 {
			frame = append(frame, 0x81, 0, 0, 9)
		}
		frame = append(frame, plain[12:]...)
		before := bytes.Clone(frame)
		postGTA(t, m, mem, sqn, gtaWQE(sqn, rtc, 0, false, frame))
		link.rx = append(link.rx, frame)
		if err := m.HandleEvents(); err != nil {
			t.Fatal(err)
		}
		if mem.data[0x4103f] != 0x20 || !bytes.Equal(mem.data[0x61000:0x61000+len(plain)], plain) {
			t.Fatalf("VLAN removal did not reach receive DMA: %x", mem.data[0x61000:0x61000+len(plain)])
		}
		if !bytes.Equal(frame, before) {
			t.Fatal("input changed")
		}
		query := hwsRequest(0, hwsSTC, stc, 16)
		binary.BigEndian.PutUint32(query[12:], 2)
		out := ownerStatus(t, m, 0xa02, query, 144, 0)
		if out[35] != 8 || out[51] != 2*tags {
			t.Fatal("descriptor was not retained")
		}
		// Reapplying an identical descriptor is harmless, but a different
		// inline edit remains pinned by the active rule.
		mustCommand(t, m, 0xa01, in)
		changed := stcModify(0, stc, 2, 8, 5, 0x70020000|uint32(3-tags)*2)
		changed[32] = 2
		ownerStatus(t, m, 0xa01, changed, 16, 6)
	}
}

func TestHWSInlineVLANPushThroughGTAAndReceiveDMA(t *testing.T) {
	for _, header := range []uint32{0x81000007, 0x88a80009} {
		m, mem, link, sqn, rtc, stc, _, _ := nicHWSFixture(t)
		in := stcModify(0, stc, 3, 0x0b, 6, 0x44000602)
		in[32] = 2
		mustCommand(t, m, 0xa01, in) // Inline insertion has no ARG resource.
		plain := ethernetFrame()
		before := bytes.Clone(plain)
		want := append(bytes.Clone(plain[:12]), byte(header>>24), byte(header>>16), byte(header>>8), byte(header))
		want = append(want, plain[12:]...)
		w := gtaWQE(sqn, rtc, 0, false, plain)
		binary.BigEndian.PutUint32(w[20:], 3<<29)
		clear(w[36:40])
		binary.BigEndian.PutUint32(w[92:], header)
		postGTA(t, m, mem, sqn, w)
		link.rx = append(link.rx, plain)
		if err := m.HandleEvents(); err != nil {
			t.Fatal(err)
		}
		if mem.data[0x4103f] != 0x20 || !bytes.Equal(mem.data[0x61000:0x61000+len(want)], want) {
			t.Fatalf("inline VLAN insertion did not reach receive DMA: %x", mem.data[0x61000:0x61000+len(want)])
		}
		if !bytes.Equal(plain, before) {
			t.Fatal("borrowed input changed")
		}
	}
}

func TestHWSVXLANDecapThroughGTAAndReceiveDMA(t *testing.T) {
	m, mem, link, sqn, rtc, stc, _, _ := nicHWSFixture(t)
	in := stcModify(0, stc, 2, 9, 5, 0x58001300)
	in[32] = 2
	mustCommand(t, m, 0xa01, in)
	inner := ethernetFrame()
	outer := make([]byte, 50+len(inner))
	copy(outer[:12], inner[:12])
	binary.BigEndian.PutUint16(outer[12:], 0x0800)
	outer[14], outer[23], outer[42] = 0x45, 17, 8
	binary.BigEndian.PutUint16(outer[16:], uint16(len(outer)-14))
	binary.BigEndian.PutUint16(outer[36:], 4789)
	binary.BigEndian.PutUint16(outer[38:], uint16(len(outer)-34))
	copy(outer[50:], inner)
	before := bytes.Clone(outer)
	postGTA(t, m, mem, sqn, gtaWQE(sqn, rtc, 0, false, outer))
	link.rx = append(link.rx, outer)
	if err := m.HandleEvents(); err != nil {
		t.Fatal(err)
	}
	if mem.data[0x4103f] != 0x20 || !bytes.Equal(mem.data[0x61000:0x61000+len(inner)], inner) {
		t.Fatalf("VXLAN removal did not reach receive DMA: %x", mem.data[0x61000:0x61000+len(inner)])
	}
	if !bytes.Equal(outer, before) {
		t.Fatal("borrowed tunnel frame changed")
	}
}
