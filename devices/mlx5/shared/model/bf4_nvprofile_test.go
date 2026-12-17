//go:build !connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"testing"
)

func TestFixedEmbeddedCPUInventoryCannotChangeBoardMode(t *testing.T) {
	m, _ := newTestModel(t)
	for phase := 0; phase < 2; phase++ {
		if phase != 0 {
			m.Reset()
		}
		m.enabled = true
		global := make([]byte, 16)
		if m.AccessManagementRegister(0x9034, false, global) != 0 || binary.BigEndian.Uint32(global) != 3 {
			t.Fatal("missing real current/factory inventory")
		}
		for _, kind := range []uint32{0, 0xdeadbeef} {
			query := make([]byte, 8)
			binary.BigEndian.PutUint32(query, kind)
			if m.AccessManagementRegister(0x9030, false, query) != 0 || binary.BigEndian.Uint32(query[4:]) != 0 {
				t.Fatal("unsupported TLV did not report zero capability mask")
			}
		}
		for _, tc := range []struct{ kind, word uint32 }{{0x0c, 1}, {0x0d, 1<<30 | 1<<25}} {
			query := make([]byte, 8)
			binary.BigEndian.PutUint32(query, tc.kind)
			if m.AccessManagementRegister(0x9030, false, query) != 0 || binary.BigEndian.Uint32(query[4:]) != map[uint32]uint32{0x0c: 3, 0x0d: 1}[tc.kind] {
				t.Fatal("fixed CPU TLV is not read-only")
			}
			for _, mode := range []uint32{0, 1, 2} {
				for _, length := range []int{16, 256} {
					payload := make([]byte, 12+length)
					binary.BigEndian.PutUint32(payload, uint32(length)|mode<<22)
					binary.BigEndian.PutUint32(payload[4:], tc.kind)
					if st := m.AccessManagementRegister(0x9024, false, payload); st != 0 {
						t.Fatalf("CPU read mode/length %d/%d rejected: %d", mode, length, st)
					}
					if binary.BigEndian.Uint32(payload) != 16|mode<<22 || binary.BigEndian.Uint32(payload[12:]) != tc.word {
						t.Fatalf("wrong fixed board profile: %x", payload)
					}
					for _, v := range payload[16:] {
						if v != 0 {
							t.Fatal("CPU GET returned reserved data")
						}
					}
					clear(payload[12:])
					if m.AccessManagementRegister(0x9024, true, payload) == 0 {
						t.Fatal("CPU write accepted")
					}
				}
			}
		}
	}
	// Unmodified mstconfig supplies over_en, writer metadata and a buffer
	// containing the previous GET. These are not authority or SET operands.
	actual := make([]byte, 268)
	binary.BigEndian.PutUint32(actual, 256|9<<16|1<<25|1<<23)
	binary.BigEndian.PutUint32(actual[4:], 0x0c)
	for i := 12; i < len(actual); i++ {
		actual[i] = 0xff
	}
	if st := m.AccessManagementRegister(0x9024, false, actual); st != 0 || binary.BigEndian.Uint32(actual[12:]) != 1 {
		t.Fatalf("MFT GET metadata rejected: %d %x", st, actual[:28])
	}
	for _, v := range actual[16:] {
		if v != 0 {
			t.Fatal("request buffer affected fixed CPU response")
		}
	}
	for _, header := range []uint32{0, 4, 12, 17, 260, 16 | 3<<22, 16 | 1<<31} {
		p := make([]byte, 28)
		binary.BigEndian.PutUint32(p, header)
		binary.BigEndian.PutUint32(p[4:], 0x0c)
		if m.AccessManagementRegister(0x9024, false, p) == 0 {
			t.Fatalf("invalid CPU header %x accepted", header)
		}
	}
}

func TestEmbeddedCPUUsesCommonMFTReadMetadata(t *testing.T) {
	m, _ := newTestModel(t)
	m.enabled = true
	query := make([]byte, 8)
	binary.BigEndian.PutUint32(query, 0x0c)
	binary.BigEndian.PutUint32(query[4:], 1<<9)
	if st := m.AccessManagementRegister(0x9030, false, query); st != 0 || binary.BigEndian.Uint32(query[4:]) != 1<<9|3 {
		t.Fatal("host selector metadata rejected", st, query)
	}
	p := make([]byte, 268)
	binary.BigEndian.PutUint32(p, 0x030c0200|256|1<<23)
	binary.BigEndian.PutUint32(p[4:], 0x0c)
	if st := m.AccessManagementRegister(0x9024, false, p); st != 0 || binary.BigEndian.Uint32(p[12:]) != 1 {
		t.Fatal("read metadata rejected", st, p[:28])
	}
	if st := m.AccessManagementRegister(0x9024, true, p); st == 0 {
		t.Fatal("metadata elevated CPU write access")
	}
}
