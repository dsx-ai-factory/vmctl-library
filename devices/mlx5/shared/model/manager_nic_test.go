// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"testing"
)

func TestManagerNICReadsAliasLocalContext(t *testing.T) {
	m, _ := newTestModel(t)
	m.embedded, m.initialized = true, true
	m.userContexts[7] = true
	m.port.lists[0] = []byte{0, 0, 2, 3, 4, 5, 6, 7}
	m.port.lists[1] = []byte{0, 0, 1, 0, 0x5e, 0, 0, 7}
	m.port.lists[2] = []byte{0, 0, 0, 17}
	for _, uid := range []byte{0, 7} {
		for _, op := range []uint16{0x750, 0x754} {
			for kind := byte(0); kind < 3; kind++ {
				if op == 0x750 && kind != 0 {
					continue
				}
				local := make([]byte, 16)
				local[3], local[12] = uid, kind
				remote := bytes.Clone(local)
				remote[8], remote[10], remote[11] = 0x80, 0xff, 0xfe
				size := 16
				if op == 0x754 {
					size = 784
				}
				got := firmware(t, m, op, remote, size)
				want := firmware(t, m, op, local, size)
				if got[0] != 0 || !bytes.Equal(got, want) {
					t.Fatal("manager alias", uid, op, kind, got[0])
				}
			}
		}
	}
	in := make([]byte, 16)
	in[8], in[10], in[11] = 0x80, 0xff, 0xfe
	for _, index := range []int{4, 6, 9, 12, 13} {
		bad := bytes.Clone(in)
		bad[index] = 0xff
		if firmware(t, m, 0x754, bad, 272)[0] != 3 {
			t.Fatal("malformed alias", index)
		}
	}
	if firmware(t, m, 0x754, in, 273)[0] != 3 {
		t.Fatal("partial list entry")
	}
	if firmware(t, m, 0x751, in, 16)[0] == 0 {
		t.Fatal("alias allowed policy write")
	}
	in[7] = 1
	if out := firmware(t, m, 0x750, in, 16); out[0] != 0 || out[15] != 0x20 {
		t.Fatal("manager ESW state query", out)
	}
	in[7] = 0
	m.embedded = false
	if firmware(t, m, 0x754, in, 272)[0] != 3 {
		t.Fatal("host gained manager access")
	}
}
