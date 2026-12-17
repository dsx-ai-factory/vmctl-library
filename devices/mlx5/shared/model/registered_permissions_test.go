// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import "testing"

func TestRegisteredKeyRDMAPermissions(t *testing.T) {
	m, mem, uid, _, _, original, _, mid := counterASOFixture(t)
	pd := get32(m.mkeys[original>>8], "mkc", "pd")
	in := registeredKeyInput(uid, pd, mid)
	// DOCA's non-MMO BlueField mmap requests remote permissions as well as
	// local permissions, even for its local-copy fallback.
	set(in[16:80], "mkc", "rr", 1)
	set(in[16:80], "mkc", "rw", 1)
	id := mustCommand(t, m, 0x200, in)
	key := id<<8 | 0x77
	copy(mem.data[0x60300:], "DOCA")
	if err := m.copyOwnedKeys(uid, pd, key, 0x100000300, key, 0x100000308, 4); err != nil {
		t.Fatal(err)
	}
	if string(mem.data[0x60308:0x6030c]) != "DOCA" {
		t.Fatal("registered local copy failed")
	}
	copy(mem.data[0x60300:], "FAIL")
	for _, change := range []func(){
		func() { m.registeredKeys[id].owner = uid + 1 },
		func() { m.registeredKeys[id].owner = uid; m.userMemory[mid].owner = uid + 1 },
	} {
		change()
		if err := m.copyOwnedKeys(uid, pd, key, 0x100000300, key, 0x100000308, 4); err == nil {
			t.Fatal("foreign mapping accepted")
		}
		if string(mem.data[0x60308:0x6030c]) != "DOCA" {
			t.Fatal("rejected copy changed destination")
		}
	}
	m.userMemory[mid].owner = uid
	set(in[16:80], "mkc", "a", 1)
	if out := firmware(t, m, 0x200, in, 16); out[0] != 3 {
		t.Fatalf("unimplemented atomic permission accepted: %x", out[0])
	}
}

// UMEM-backed requests can name the registered mapping with one translation
// word rather than supplying an inline page array. The UMEM owns the pages.
func TestRegisteredKeyUMEMTranslationReference(t *testing.T) {
	m, _, uid, _, _, original, _, mid := counterASOFixture(t)
	pd := get32(m.mkeys[original>>8], "mkc", "pd")
	memory := m.userMemory[mid]
	memory.offset = 0xf000
	memory.PageShift = 16
	memory.Pages = []uint64{0x100003, 0x200003, 0x300003}
	in := registeredKeyInput(uid, pd, mid)
	set(in[16:80], "mkc", "start_addr", 0x10000f000)
	set(in[16:80], "mkc", "len", 0x20000)
	set(in[16:80], "mkc", "log_page_size", 16)
	id := mustCommand(t, m, 0x200, in)
	if !m.receiveKeyRange(uid, id<<8|0x77, pd, 0x10000f000, 0x20000) {
		t.Fatal("full UMEM extent rejected")
	}
	if m.receiveKeyRange(uid, id<<8|0x77, pd, 0x10000f000, 0x20001) {
		t.Fatal("key extent exceeded")
	}
	memory.Pages = memory.Pages[:2]
	if m.receiveKeyRange(uid, id<<8|0x77, pd, 0x10000f000, 0x20000) {
		t.Fatal("truncated UMEM accepted")
	}
	if out := firmware(t, m, 0x200, in, 16); out[0] != 3 {
		t.Fatal("creation outside UMEM accepted")
	}
	memory.Pages = append(memory.Pages, 0x300003)
	memory.owner = uid + 1
	if out := firmware(t, m, 0x200, in, 16); out[0] != 3 {
		t.Fatal("foreign UMEM accepted")
	}
}
