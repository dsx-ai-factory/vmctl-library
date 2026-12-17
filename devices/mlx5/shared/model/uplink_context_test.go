// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"testing"
)

func TestUplinkNICContextIsolation(t *testing.T) {
	m, _ := newTestModel(t)
	m.embedded, m.initialized = true, true
	m.userContexts[7] = true
	m.SetMAC([6]byte{2, 1, 2, 3, 4, 5})
	m.port.mtu = 4118
	// Deliberately differ from the physical port; none of the NIC policy leaks.
	set(m.port.context[:], "nic_vport_context", "mtu", 1522)
	set(m.port.context[:], "nic_vport_context", "roce_en", 1)
	m.port.lists[0] = make([]byte, 8)
	m.remoteVportPresent = false
	in := make([]byte, 16)
	in[8], in[10], in[11] = 0x80, 0xff, 0xff
	for _, uid := range []byte{0, 7} {
		in[3] = uid
		for kind := byte(0); kind < 3; kind++ {
			in[12] = kind
			for _, size := range []int{272, 784} {
				out := firmware(t, m, 0x754, in, size)
				expected := make([]byte, size)
				set(expected[16:272], "nic_vport_context", "mtu", 4118)
				set(expected[16:272], "nic_vport_context", "allowed_list_type", uint64(kind))
				copy(expected[262:268], m.port.mac[:])
				if !bytes.Equal(out, expected) {
					t.Fatal("uplink context leaked NIC state", uid, kind)
				}
			}
		}
	}
	in[3], in[12] = 0, 0
	for _, index := range []int{4, 6, 8, 9, 10, 11, 12, 13} {
		bad := bytes.Clone(in)
		bad[index] = 3
		if firmware(t, m, 0x754, bad, 272)[0] == 0 {
			t.Fatal("invalid selector accepted", index)
		}
	}
	if firmware(t, m, 0x754, in, 273)[0] != 3 {
		t.Fatal("unaligned list")
	}
	if firmware(t, m, 0x754, in, 16)[0] != 0x51 {
		t.Fatal("short output")
	}
	write := make([]byte, 512)
	copy(write, in)
	if firmware(t, m, 0x755, write, 16)[0] == 0 {
		t.Fatal("uplink write accepted")
	}
	m.embedded = false
	if firmware(t, m, 0x754, in, 272)[0] != 3 {
		t.Fatal("host role accepted")
	}
	m.embedded, m.initialized = true, false
	if firmware(t, m, 0x754, in, 272)[0] != 4 {
		t.Fatal("inactive manager")
	}
	m.Reset()
	m.initialized = true
	out := firmware(t, m, 0x754, in, 272)
	if out[0] != 0 || get(out[16:], "nic_vport_context", "mtu") != 1522 {
		t.Fatal("reset profile")
	}
}
