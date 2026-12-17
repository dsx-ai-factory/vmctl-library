// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestESWContextQueriesAndAuthority(t *testing.T) {
	m, _ := newTestModel(t)
	m.embedded, m.initialized = true, true
	m.userContexts[7] = true
	for _, uid := range []uint16{0, 7} {
		for _, port := range []uint16{hostVport, managerVport, uplinkVport} {
			in := make([]byte, 16)
			binary.BigEndian.PutUint16(in[2:], uid)
			in[8] = 0x80
			binary.BigEndian.PutUint16(in[10:], port)
			out := firmware(t, m, 0x752, in, 272)
			if out[0] != 0 || !allZero(out[16:]) {
				t.Fatal("unsupported features advertised", uid, port, out[0])
			}
		}
	}
	self := make([]byte, 16)
	if out := firmware(t, m, 0x752, self, 272); out[0] != 0 {
		t.Fatal("self manager selector", out[0])
	}
	for _, index := range []int{4, 6, 8, 9, 11, 12} {
		bad := bytes.Clone(self)
		bad[index] = 1
		if out := firmware(t, m, 0x752, bad, 272); out[0] != 3 {
			t.Fatal("reserved/invalid selector", index, out[0])
		}
	}
	self[8], self[11] = 0x80, 1
	if out := firmware(t, m, 0x752, self, 272); out[0] != 3 {
		t.Fatal("invented VF")
	}
	self[11] = 0
	m.embedded = false
	if out := firmware(t, m, 0x752, self, 272); out[0] != 3 {
		t.Fatal("host manager access")
	}
	m.embedded = true
	m.initialized = false
	if out := firmware(t, m, 0x752, self, 272); out[0] != 4 {
		t.Fatal("inactive manager")
	}
	m.initialized = true
	if out := firmware(t, m, 0x752, self, 16); out[0] != 0x51 {
		t.Fatal("short output")
	}
	for _, uid := range []uint16{0, 7} {
		in := make([]byte, 272)
		binary.BigEndian.PutUint16(in[2:], uid)
		in[8], in[15], in[16] = 0x80, 0xa, 0x10
		if out := firmware(t, m, 0x753, in, 16); out[0] == 0 {
			t.Fatal("unimplemented S-VLAN write accepted")
		}
	}
}
