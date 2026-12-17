// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"encoding/hex"
	"testing"
)

func TestVendorKernelHWSDefaultTablePermissions(t *testing.T) {
	m, _ := newTestModel(t)
	m.enabled, m.initialized, m.embedded, m.eswitchManager = true, true, true, true
	// Captured vendor 7.0.0-1016-nvidia-64k CREATE_FLOW_TABLE: FDB,
	// reformat+decap permissions, level 254, rtc_valid, no initial RTC.
	in, err := hex.DecodeString("093000000000000000000000000000000400000000000000c0fe8000000000000000000000000000000000000000000000000000000000000000000000000000")
	if err != nil {
		t.Fatal(err)
	}
	id := mustCommand(t, m, 0x930, in)
	ft := m.tables[id]
	if ft == nil || !ft.rtc || ft.kind != 4 || ft.owner != 0 || ft.context[0] != 0xc0 || ft.context[1] != 254 {
		t.Fatal("kernel default RTC table was not retained")
	}
	for _, flag := range []byte{0x20, 0x10, 8, 4, 2, 1} {
		bad := append([]byte(nil), in...)
		bad[24] |= flag
		ownerStatus(t, m, 0x930, bad, 16, 3)
	}
	destroy := make([]byte, 64)
	destroy[16] = 4
	binary.BigEndian.PutUint32(destroy[20:], id)
	mustCommand(t, m, 0x931, destroy)
}

func TestVendorKernelFreeMTTCapacityIsBoundedAndCannotDMA(t *testing.T) {
	m, _, _ := packetFixture(t)
	in := make([]byte, 272)
	ctx := in[16:80]
	for name, v := range map[string]uint64{"free": 1, "umr_en": 1, "lr": 1, "access_mode_1_0": 1, "qpn": 0xffffff, "mkey_7_0": 17, "pd": 1, "translations_octword_size": 65536, "log_page_size": 16} {
		set(ctx, "mkc", name, v)
	}
	id := mustCommand(t, m, 0x200, in)
	if len(m.mkeyPages[id]) != 131072 || m.keyAllows(id<<8|17, 1, false) {
		t.Fatal("free kernel key capacity or DMA authorization")
	}
	destroy := make([]byte, 16)
	binary.BigEndian.PutUint32(destroy[8:], id)
	mustCommand(t, m, 0x202, destroy)
	if m.mkeyPages[id] != nil {
		t.Fatal("translations retained after destruction")
	}
	count := len(m.mkeys)
	for _, words := range []uint64{65537, 1 << 31} {
		set(ctx, "mkc", "translations_octword_size", words)
		ownerStatus(t, m, 0x200, in, 16, 3)
		if len(m.mkeys) != count {
			t.Fatal("rejected allocation retained a key")
		}
	}
}

func TestHWSSourceQPNRuleProgramsAndDistinguishesQueues(t *testing.T) {
	m, mem, _, sqn, old, table := gtaFixture(t)
	def := hwsRequest(0, hwsDefiner, 0, 144)
	def[35] = 61
	def[51] = 29
	def[133], def[134], def[135] = 0xff, 0xff, 0xff
	did := mustCommand(t, m, 0xa00, def)
	create := hwsRequest(0, hwsRTC, 0, 144)
	copy(create[16:], m.hwsLeaves[resourceKey{hwsRTC, old}].context[:])
	binary.BigEndian.PutUint32(create[44:], did)
	rtc := mustCommand(t, m, 0xa00, create)
	mustCommand(t, m, 0x93c, rtcBind(0, table, 0, rtc))
	frame := ethernetFrame()
	match := packetMatch(frame)
	set(match[64:], "fte_match_set_misc", "source_sqn", 0x123456)
	tag, err := m.selectTag(m.hwsLeaves[resourceKey{hwsDefiner, did}], match)
	if err != nil {
		t.Fatal(err)
	}
	w := gtaWQE(sqn, rtc, 0, false, frame)
	copy(w[96:], tag[:32])
	postGTA(t, m, mem, sqn, w)
	if mem.data[0x4003f] != 0 {
		t.Fatal("source QPN GTA rejected")
	}
	hit, _, err := m.rtcMatch(m.tables[table], match)
	if err != nil || hit == nil {
		t.Fatalf("matching source queue missed: %v", err)
	}
	set(match[64:], "fte_match_set_misc", "source_sqn", 0x123457)
	hit, _, err = m.rtcMatch(m.tables[table], match)
	if err != nil || hit != nil {
		t.Fatalf("different source queue matched: %v", err)
	}
}
