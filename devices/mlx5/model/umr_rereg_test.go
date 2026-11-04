// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"bytes"
	"encoding/binary"
	"slices"
	"testing"
)

func umrReregFixture(t *testing.T) (*Model, *memory, *nicObject, uint32) {
	t.Helper()
	m, mem, _ := packetFixture(t)
	in := make([]byte, 272)
	for name, value := range map[string]uint64{
		"free": 1, "access_mode_1_0": 1, "umr_en": 1, "pd": 1,
		"qpn": 0xffffff, "mkey_7_0": 0x45, "log_page_size": 12,
		"translations_octword_size": 2,
	} {
		set(in[16:80], "mkc", name, value)
	}
	key := mustCommand(t, m, 0x200, in)<<8 | 0x45
	sq := m.objects[resourceKey{0x904, 1}]
	sq.registrationOnly = true
	w := umrReregRequest(key, 0xa0, 1<<29|1<<7|1<<6|1<<1|1|1<<17|1<<18|1<<19|1<<20)
	for name, value := range map[string]uint64{
		"pd": 1, "start_addr": 0x100000000, "len": 8192, "log_page_size": 12,
		"lr": 1, "lw": 1, "rr": 1, "rw": 1,
	} {
		set(w[64:128], "mkc", name, value)
	}
	w = append(w, make([]byte, 64)...)
	binary.BigEndian.PutUint16(w[20:], 4)
	binary.BigEndian.PutUint64(w[128:], 0x60003)
	binary.BigEndian.PutUint64(w[136:], 0x90003)
	if ok, err := m.applyUMR(sq, w); err != nil || !ok {
		t.Fatalf("register fixture MR: %v %v", ok, err)
	}
	return m, mem, sq, key
}

func umrReregRequest(key uint32, flags byte, mask uint64) []byte {
	w := make([]byte, 128)
	w[3], w[16] = 0x25, flags
	binary.BigEndian.PutUint32(w[12:], key)
	binary.BigEndian.PutUint64(w[24:], mask)
	return w
}

func TestUMRReregAccessAndProtectionDomain(t *testing.T) {
	m, mem, sq, key := umrReregFixture(t)
	pd := mustCommand(t, m, 0x800, make([]byte, 16))
	dma := infiniBandMemory{model: m}
	// Linux mlx5r_umr_rereg_pd_access sends a 128-byte inline context-only
	// UMR: CHECK_FREE plus access/PD masks and no translation entries.
	w := umrReregRequest(key, 0xc0, 1<<7|1<<17|1<<18|1<<19|1<<20|1<<21)
	set(w[64:], "mkc", "pd", uint64(pd))
	set(w[64:], "mkc", "lr", 1)
	set(w[64:], "mkc", "lw", 1)
	pages := slices.Clone(m.mkeyPages[key>>8])
	if ok, err := m.applyUMR(sq, w); err != nil || !ok {
		t.Fatalf("reregister PD/access: %v %v", ok, err)
	}
	if !slices.Equal(pages, m.mkeyPages[key>>8]) {
		t.Fatal("context-only reregistration changed translations")
	}
	if err := dma.Write(1, key, 0x100000000, []byte("old PD"), false); err == nil {
		t.Fatal("reregistered MR still authorized old protection domain")
	}
	if err := dma.Write(pd, key, 0x100000000, []byte("remote"), true); err == nil {
		t.Fatal("removed remote-write permission still authorized DMA")
	}
	if err := dma.Write(pd, key, 0x100000000, []byte("local"), false); err != nil {
		t.Fatal(err)
	}
	if string(mem.data[0x60000:0x60005]) != "local" {
		t.Fatal("local permission or address mapping changed")
	}
	set(w[64:], "mkc", "pd", 1)
	set(w[64:], "mkc", "rw", 1)
	set(w[64:], "mkc", "a", 1)
	if ok, err := m.applyUMR(sq, w); err != nil || !ok {
		t.Fatalf("restore PD/access: %v %v", ok, err)
	}
	if get(m.mkeys[key>>8], "mkc", "a") != 1 {
		t.Fatal("atomic permission mask was not applied")
	}
	if err := dma.Write(1, key, 0x100000000, []byte("restored"), true); err != nil {
		t.Fatal(err)
	}
	if err := dma.Write(pd, key, 0x100000000, []byte("wrong"), false); err == nil {
		t.Fatal("restoring PD left the temporary PD authorized")
	}
}

func TestUMRReregTranslationRevokesOldAddress(t *testing.T) {
	m, mem, sq, key := umrReregFixture(t)
	// The Linux translation-change path revokes the old MR before changing
	// its PAS. No DMA may use either address until the replacement is enabled.
	revoke := umrReregRequest(key, 0x80, 1<<29|1<<7)
	set(revoke[64:], "mkc", "free", 1)
	set(revoke[64:], "mkc", "pd", 1)
	if ok, err := m.applyUMR(sq, revoke); err != nil || !ok {
		t.Fatalf("revoke before translation change: %v %v", ok, err)
	}
	if m.keyRange(key, 1, 0x100000000, 1, true) {
		t.Fatal("revoked MR still allowed DMA")
	}
	w := umrReregRequest(key, 0xa0, 1<<29|1<<6|1<<1|1)
	for name, value := range map[string]uint64{"start_addr": 0x200000ff0, "len": 32, "log_page_size": 12} {
		set(w[64:], "mkc", name, value)
	}
	w = append(w, make([]byte, 64)...)
	binary.BigEndian.PutUint16(w[20:], 4)
	binary.BigEndian.PutUint64(w[128:], 0xa0003)
	binary.BigEndian.PutUint64(w[136:], 0xb0003)
	if ok, err := m.applyUMR(sq, w); err != nil || !ok {
		t.Fatalf("reregister translated address: %v %v", ok, err)
	}
	if m.keyRange(key, 1, 0x100000000, 1, true) {
		t.Fatal("old receive SGE remained valid after translation change")
	}
	payload := bytes.Repeat([]byte{0x6b}, 32)
	if err := (infiniBandMemory{model: m}).Write(1, key, 0x200000ff0, payload, true); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(mem.data[0xa0ff0:0xa1000], payload[:16]) || !bytes.Equal(mem.data[0xb0000:0xb0010], payload[16:]) || !allZero(mem.data[0x60000:0x60020]) {
		t.Fatal("replacement translation did not preserve new offset/page boundaries")
	}
}

func TestUMRReregInvalidUpdatePreservesLiveRegistration(t *testing.T) {
	m, _, sq, key := umrReregFixture(t)
	w := umrReregRequest(key, 0xc0, 1<<7|1<<18|1<<20)
	set(w[64:], "mkc", "pd", 0xffffff)
	old := bytes.Clone(m.mkeys[key>>8])
	pages := slices.Clone(m.mkeyPages[key>>8])
	if ok, err := m.applyUMR(sq, w); err != nil || ok {
		t.Fatalf("invalid PD update: %v %v", ok, err)
	}
	if !bytes.Equal(old, m.mkeys[key>>8]) || !slices.Equal(pages, m.mkeyPages[key>>8]) {
		t.Fatal("failed reregistration partially changed context or translations")
	}
	if err := (infiniBandMemory{model: m}).Write(1, key, 0x100000000, []byte("still valid"), true); err != nil {
		t.Fatal(err)
	}
}
