// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"testing"
)

func TestUserNICIdentity(t *testing.T) {
	m, _ := newTestModel(t)
	m.enabled = true
	m.userContexts[3] = true
	nic := make([]byte, 144)
	binary.BigEndian.PutUint16(nic[2:], 3)
	binary.BigEndian.PutUint16(nic[6:], 1)
	binary.BigEndian.PutUint16(nic[10:], 0xc00d)
	if out := firmware(t, m, 0xb0c, nic, 144); out[0] != 0 || out[17] != 1 {
		t.Fatalf("NIC_CAP discovery: %x", out)
	}
	in := make([]byte, 80)
	binary.BigEndian.PutUint16(in[2:], 3)
	binary.BigEndian.PutUint16(in[6:], 1)
	binary.BigEndian.PutUint16(in[10:], 0xc01c)
	binary.BigEndian.PutUint32(in[20:], 2)
	out := firmware(t, m, 0xb0c, in, 80)
	if out[0] != 0 || out[16] != 0x80 {
		t.Fatalf("identity status/valid: %x", out)
	}
	want := byte(0x80)
	if m.connectX9 {
		want = 0
	}
	if out[48] != want {
		t.Fatalf("BlueField identity: got %x, want %x", out[48], want)
	}
	caps := m.maximumCaps()
	if caps[26]&0x20 == 0 || caps[74]&0x40 == 0 {
		t.Fatal("missing identity query capability gates")
	}
	// Discovery must not advertise a native DMA queue that is not implemented.
	if caps[42]&0x10 != 0 || caps[233]&0x80 != 0 {
		t.Fatal("identity query advertised native DMA")
	}
	for _, tc := range []struct {
		name string
		edit func([]byte)
	}{
		{"write", func(b []byte) { b[7] = 0 }},
		{"unknown register", func(b []byte) { b[11]++ }},
		{"unknown group", func(b []byte) { b[23] = 3 }},
		{"reserved", func(b []byte) { b[24] = 1 }},
		{"unknown owner", func(b []byte) { b[3] = 123 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := append([]byte(nil), in...)
			tc.edit(b)
			out := firmware(t, m, 0xb0c, b, 80)
			if out[0] == 0 {
				t.Fatal("invalid query accepted")
			}
		})
	}
	m.enabled = false
	if out := firmware(t, m, 0xb0c, in, 80); out[0] != 4 {
		t.Fatalf("disabled status: %x", out[0])
	}
}

func TestReportedRDMAMessageLimit(t *testing.T) {
	m, _ := newTestModel(t)
	caps := m.maximumCaps()
	if got := uint64(1) << get(caps[:], "cmd_hca_cap", "log_max_msg"); got != 1<<20 {
		t.Fatalf("advertised RDMA message size: got %d, want 1048576", got)
	}
}

func TestBoundedIndirectUMRCapability(t *testing.T) {
	m, _ := newTestModel(t)
	m.enabled = true
	m.userContexts[3] = true
	for _, cx9 := range []bool{false, true} {
		for _, uid := range []uint16{0, 3} {
			for _, current := range []uint16{0, 1} {
				m.connectX9 = cx9
				in := steeringRequest(uid, 16)
				binary.BigEndian.PutUint16(in[6:], current)
				out := firmware(t, m, 0x100, in, 4112)
				if out[0] != 0 {
					t.Fatalf("query failed: %x", out[:16])
				}
				enabled := !cx9 && uid != 0
				log, disabled := get(out[16:], "cmd_hca_cap", "log_max_klm_list_size"), get(out[16:], "cmd_hca_cap", "umr_indirect_mkey_disabled")
				if enabled && (log != 9 || disabled != 0) || !enabled && (log != 0 || disabled != 1) {
					t.Fatalf("cx9=%v uid=%d current=%d: log=%d disabled=%d", cx9, uid, current, log, disabled)
				}
			}
		}
	}
}
