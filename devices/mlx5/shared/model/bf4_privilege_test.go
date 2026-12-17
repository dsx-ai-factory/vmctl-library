//go:build !connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/privilege"
	"testing"
)

func TestBF4PrivilegeCannotBeElevatedAndSurvivesReset(t *testing.T) {
	for _, embedded := range []bool{false, true} {
		m, _ := newTestModel(t)
		m.ConfigureFunction(embedded, true, 9, nil)
		m.ConfigureESwitchManager(true)
		for _, reset := range []bool{false, true} {
			if reset {
				m.Reset()
			}
			m.enabled = true
			for _, mode := range []uint32{privilege.Limited, 0, privilege.Limited | 0x10} {
				in := make([]byte, 32)
				binary.BigEndian.PutUint16(in[10:], 0x9024)
				binary.BigEndian.PutUint32(in[16:], 4)
				binary.BigEndian.PutUint32(in[20:], privilege.NVHostPrivilege)
				binary.BigEndian.PutUint32(in[28:], mode)
				out := make([]byte, 32)
				if err := m.accessRegister(in, out); err != nil {
					t.Fatal(err)
				}
				if (out[0] == 0) != (embedded && mode == privilege.Limited) {
					t.Fatalf("embedded=%v reset=%v mode=%x out=%x", embedded, reset, mode, out)
				}
				binary.BigEndian.PutUint16(in[6:], 1)
				clear(out)
				if err := m.accessRegister(in, out); err != nil {
					t.Fatal(err)
				}
				if out[0] != 0 || binary.BigEndian.Uint32(out[28:]) != privilege.Limited {
					t.Fatalf("privilege changed: %x", out)
				}
			}
			if m.eswitchManager != embedded {
				t.Fatal("host acquired manager capability")
			}
		}
	}
}

func TestBF4PrivilegeRejectsMalformedRegisters(t *testing.T) {
	m, _ := newTestModel(t)
	m.ConfigureFunction(true, true, 9, nil)
	m.enabled = true
	for _, header := range []uint32{0, 3, 8, 260, 4 | 3<<22, 4 | 1<<31} {
		in := make([]byte, 32)
		binary.BigEndian.PutUint16(in[6:], 1)
		binary.BigEndian.PutUint16(in[10:], 0x9024)
		binary.BigEndian.PutUint32(in[16:], header)
		binary.BigEndian.PutUint32(in[20:], privilege.NVHostPrivilege)
		out := make([]byte, 32)
		if err := m.accessRegister(in, out); err != nil {
			t.Fatal(err)
		}
		if out[0] == 0 {
			t.Fatalf("accepted header %x", header)
		}
	}
}
