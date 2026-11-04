// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"bytes"
	"encoding/binary"
	"slices"
	"testing"
)

func ibMTTRequest(pages uint64) []byte {
	in := make([]byte, 272)
	for name, value := range map[string]uint64{
		"free": 1, "access_mode_1_0": 1, "umr_en": 1, "pd": 1,
		"qpn": 0xffffff, "mkey_7_0": 0x45, "log_page_size": 12,
		"translations_octword_size": (pages + 1) / 2,
	} {
		set(in[16:80], "mkc", name, value)
	}
	return in
}

func TestInfiniBandKernelMRCacheLeavesRoomForLargeRegistration(t *testing.T) {
	m, mem := ibFirmwareFixture(t, 0x100)
	// Linux v7.0 mlx5/core/main.c profile 2 and mlx5/mr.c refill to twice
	// each cache limit: 500 keys in twelve classes, then 64/32/16/8.
	// Empty cache reservations must not consume populated translation RAM.
	for order, count := range []int{500, 500, 500, 500, 500, 500, 500, 500, 500, 500, 500, 500, 64, 32, 16, 8} {
		request := ibMTTRequest(4 << order)
		for i := 0; i < count; i++ {
			mustCommand(t, m, 0x200, request)
		}
	}
	for id, pages := range m.mkeyPages {
		if pages == nil || len(pages) != 0 {
			t.Fatalf("free cache key %d eagerly materialized translations", id)
		}
	}
	key := mustCommand(t, m, 0x200, ibMTTRequest(256))<<8 | 0x45
	sq := &nicObject{registrationOnly: true}
	w := umrReregRequest(key, 0xa0, 1<<29|1<<6|1|1<<17|1<<18)
	set(w[64:], "mkc", "start_addr", 0x100000008)
	set(w[64:], "mkc", "len", 512<<10)
	set(w[64:], "mkc", "lr", 1)
	set(w[64:], "mkc", "lw", 1)
	// Google's 128-page allocation can span 129 pages with its default
	// alignment. The kernel rounds the translation upload to 64 bytes.
	w = append(w, make([]byte, 136*8)...)
	binary.BigEndian.PutUint16(w[20:], 68)
	for i := 0; i < 129; i++ {
		binary.BigEndian.PutUint64(w[128+i*8:], uint64((i+1)*4096)|3)
	}
	if ok, err := m.applyUMR(sq, w); err != nil || !ok {
		t.Fatalf("register 129-page MR after cache fill: %v %v", ok, err)
	}
	if len(m.mkeyPages[key>>8]) != 136 {
		t.Fatal("registration did not materialize only its uploaded prefix")
	}
	payload := bytes.Repeat([]byte{0x39, 0xa7}, 256<<10)
	if ok, err := m.keyTransfer(key, 1, 0x100000008, payload, true); err != nil || !ok {
		t.Fatalf("512 KiB translated transfer: %v %v", ok, err)
	}
	if !bytes.Equal(mem.data[0x1008:0x81008], payload) || m.keyRange(key, 1, 0x100080008, 1, true) {
		t.Fatal("large MR translation or end boundary changed")
	}
}

func TestInfiniBandMKeyCountAndRetirementBounds(t *testing.T) {
	m, _ := ibFirmwareFixture(t, 0x100)
	caps := infiniBandCaps()
	if get(caps[:], "cmd_hca_cap", "log_max_mkey") != 14 {
		t.Fatal("IB MKEY count is not advertised truthfully")
	}
	for len(m.mkeys) < 1<<14 {
		mustCommand(t, m, 0x200, ibMTTRequest(1<<18))
	}
	before := m.ib.nextMKey
	if out := firmware(t, m, 0x200, ibMTTRequest(4), 16); out[0] != 0xf || m.ib.nextMKey != before {
		t.Fatal("MKEY count exhaustion changed state or returned wrong status")
	}
	destroy := make([]byte, 16)
	binary.BigEndian.PutUint32(destroy[8:], 2)
	mustCommand(t, m, 0x202, destroy)
	if id := mustCommand(t, m, 0x200, ibMTTRequest(4)); id != before {
		t.Fatal("destroy did not release count capacity with a fresh index")
	}
	if out := firmware(t, m, 0x200, ibMTTRequest((1<<18)+2), 16); out[0] != 3 {
		t.Fatal("oversized per-key reservation accepted")
	}
}

func TestInfiniBandMTTMaterializationBudgetAndReclaim(t *testing.T) {
	m, _ := ibFirmwareFixture(t, 0x100)
	sq := &nicObject{registrationOnly: true}
	w := umrReregRequest(0, 0xa0, 0)
	w = append(w, make([]byte, 65536*8)...)
	binary.BigEndian.PutUint16(w[20:], 32768)
	var first uint32
	for i := 0; i < 64; i++ {
		id := mustCommand(t, m, 0x200, ibMTTRequest(1<<18))
		if i == 0 {
			first = id
		}
		binary.BigEndian.PutUint32(w[12:], id<<8|0x45)
		if ok, err := m.applyUMR(sq, w); err != nil || !ok {
			t.Fatalf("populate table %d: %v %v", i, ok, err)
		}
	}
	id := mustCommand(t, m, 0x200, ibMTTRequest(1<<18))
	before := bytes.Clone(m.mkeys[id])
	binary.BigEndian.PutUint32(w[12:], id<<8|0x45)
	if ok, err := m.applyUMR(sq, w); err != nil || ok {
		t.Fatalf("over-budget UMR: %v %v", ok, err)
	}
	if !bytes.Equal(before, m.mkeys[id]) || m.mkeyPages[id] == nil || len(m.mkeyPages[id]) != 0 {
		t.Fatal("failed UMR mutated the key or translation allocation")
	}
	destroy := make([]byte, 16)
	binary.BigEndian.PutUint32(destroy[8:], first)
	mustCommand(t, m, 0x202, destroy)
	if ok, err := m.applyUMR(sq, w); err != nil || !ok {
		t.Fatalf("destroy did not reclaim translation budget: %v %v", ok, err)
	}
	m.resetResources()
	if len(m.mkeys) != 0 || len(m.mkeyPages) != 0 {
		t.Fatal("reset retained memory keys or translations")
	}
	mustCommand(t, m, 0x800, make([]byte, 16))
	id = mustCommand(t, m, 0x200, ibMTTRequest(1<<18))
	binary.BigEndian.PutUint32(w[12:], id<<8|0x45)
	if ok, err := m.applyUMR(sq, w); err != nil || !ok {
		t.Fatalf("reset did not reclaim translation budget: %v %v", ok, err)
	}
}

func TestInfiniBandLazyMTTUploadAndActivationBounds(t *testing.T) {
	m, _ := ibFirmwareFixture(t, 0x100)
	key := mustCommand(t, m, 0x200, ibMTTRequest(4))<<8 | 0x45
	sq := &nicObject{registrationOnly: true}
	noop := umrReregRequest(key, 0xa0, 0)
	if ok, err := m.applyUMR(sq, noop); err != nil || !ok || m.mkeyPages[key>>8] == nil {
		t.Fatalf("context-only free update lost its reservation: %v %v", ok, err)
	}
	activate := umrReregRequest(key, 0xa0, 1<<29|1<<6|1|1<<17|1<<18)
	for name, value := range map[string]uint64{
		"start_addr": 0x100000008, "len": 4096, "lr": 1, "lw": 1,
	} {
		set(activate[64:], "mkc", name, value)
	}
	before := bytes.Clone(m.mkeys[key>>8])
	if ok, err := m.applyUMR(sq, activate); err != nil || ok {
		t.Fatalf("unpopulated table activation: %v %v", ok, err)
	}
	if !bytes.Equal(before, m.mkeys[key>>8]) || len(m.mkeyPages[key>>8]) != 0 {
		t.Fatal("failed empty-table activation mutated the registration")
	}
	// Upload a later chunk first. Unwritten holes occupy bounded storage,
	// but cannot authorize DMA when the MR becomes active.
	tail := append(umrReregRequest(key, 0xb0, 0), make([]byte, 16)...)
	binary.BigEndian.PutUint16(tail[20:], 1)
	binary.BigEndian.PutUint16(tail[22:], 1)
	binary.BigEndian.PutUint64(tail[128:], 0x3003)
	binary.BigEndian.PutUint64(tail[136:], 0x4003)
	if ok, err := m.applyUMR(sq, tail); err != nil || !ok {
		t.Fatalf("offset translation upload: %v %v", ok, err)
	}
	set(activate[64:], "mkc", "start_addr", 0x100000000)
	set(activate[64:], "mkc", "len", 4*4096)
	if ok, err := m.applyUMR(sq, activate); err != nil || ok {
		t.Fatalf("activation with untranslated holes: %v %v", ok, err)
	}
	if !bytes.Equal(before, m.mkeys[key>>8]) || !slices.Equal(m.mkeyPages[key>>8], []uint64{0, 0, 0x3003, 0x4003}) {
		t.Fatal("failed partial-table activation mutated the registration")
	}
	head := append(bytes.Clone(activate), make([]byte, 16)...)
	binary.BigEndian.PutUint16(head[20:], 1)
	binary.BigEndian.PutUint64(head[128:], 0x1003)
	binary.BigEndian.PutUint64(head[136:], 0x2003)
	if ok, err := m.applyUMR(sq, head); err != nil || !ok || !m.keyRange(key, 1, 0x100000000, 4*4096, true) {
		t.Fatalf("activate complete split upload: %v %v", ok, err)
	}
	// Final 64-byte alignment padding may not expand the reserved capacity.
	bad := append(umrReregRequest(key, 0xc0, 0), make([]byte, 64)...)
	binary.BigEndian.PutUint16(bad[20:], 4)
	binary.BigEndian.PutUint64(bad[128+4*8:], 0x5003)
	before = bytes.Clone(m.mkeys[key>>8])
	if ok, err := m.applyUMR(sq, bad); err != nil || ok {
		t.Fatalf("nonzero translation padding: %v %v", ok, err)
	}
	if !bytes.Equal(before, m.mkeys[key>>8]) || !slices.Equal(m.mkeyPages[key>>8], []uint64{0x1003, 0x2003, 0x3003, 0x4003}) {
		t.Fatal("failed upload changed the active translations")
	}
}

func TestEthernetMKeyCapacityUnchanged(t *testing.T) {
	m, _, _ := packetFixture(t)
	caps := generalCaps()
	if get(caps[:], "cmd_hca_cap", "log_max_mkey") != 6 {
		t.Fatal("Ethernet MKEY capability changed")
	}
	id := mustCommand(t, m, 0x200, ibMTTRequest(4))
	if len(m.mkeyPages[id]) != 4 {
		t.Fatal("Ethernet translation allocation changed")
	}
	if out := firmware(t, m, 0x200, ibMTTRequest(65538), 16); out[0] != 3 {
		t.Fatal("Ethernet per-key capacity changed")
	}
	for len(m.mkeys) < 64 {
		mustCommand(t, m, 0x200, ibMTTRequest(4))
	}
	if out := firmware(t, m, 0x200, ibMTTRequest(4), 16); out[0] != 0xf {
		t.Fatal("Ethernet key count changed")
	}
}
