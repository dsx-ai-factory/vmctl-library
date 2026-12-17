//go:build connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/privilege"
	"testing"
)

func TestManagedCX9PrivilegeIsExistingImmutableRolePolicy(t *testing.T) {
	for _, embedded := range []bool{false, true} {
		m, _ := newTestModel(t)
		m.ConfigureFunction(embedded, true, 7, nil)
		m.enabled = true
		p := make([]byte, 16)
		if st := m.AccessManagementRegister(0x9034, false, p); st != 0 {
			t.Fatal(st)
		}
		want := uint32(3)
		if embedded {
			want |= 4
		}
		if binary.BigEndian.Uint32(p) != want {
			t.Fatal("wrong caller privilege", p)
		}
		p = make([]byte, 16)
		binary.BigEndian.PutUint32(p, 4)
		binary.BigEndian.PutUint32(p[4:], privilege.NVHostPrivilege)
		binary.BigEndian.PutUint32(p[12:], privilege.Limited|7)
		st := m.AccessManagementRegister(0x9024, true, p)
		if (st == 0) != embedded {
			t.Fatalf("embedded=%v restriction status=%d", embedded, st)
		}
		if embedded {
			clear(p[12:])
			if st := m.AccessManagementRegister(0x9024, true, p); st == 0 {
				t.Fatal("restricted board elevated")
			}
			m.Reset()
			m.enabled = true
			if st := m.AccessManagementRegister(0x9024, false, p); st != 0 || binary.BigEndian.Uint32(p[12:]) != privilege.Limited {
				t.Fatal("reset lost fixed policy", st, p)
			}
		}
	}
}
