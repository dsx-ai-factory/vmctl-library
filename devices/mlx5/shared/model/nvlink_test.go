// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/nvconfig"
	"testing"
)

func TestFixedEthernetNVConfigUsesModelManagementAuthority(t *testing.T) {
	for _, embedded := range []bool{false, true} {
		m, _ := newTestModel(t)
		m.ConfigureFunction(embedded, true, 7, nil)
		m.enabled = true
		for _, kind := range []uint32{nvconfig.LinkPort1, nvconfig.LinkPort2} {
			query := make([]byte, 8)
			binary.BigEndian.PutUint32(query, kind)
			if st := m.AccessManagementRegister(0x9030, false, query); st != 0 || binary.BigEndian.Uint32(query[4:]) != 3 {
				t.Fatal("Ethernet capabilities", st, query)
			}
			p := make([]byte, 16)
			binary.BigEndian.PutUint32(p, 0x030c0204)
			binary.BigEndian.PutUint32(p[4:], kind)
			binary.BigEndian.PutUint32(p[12:], 8)
			if st := m.AccessManagementRegister(0x9024, true, p); (st == 0) != embedded {
				t.Fatalf("embedded=%v set=%d", embedded, st)
			}
			binary.BigEndian.PutUint32(p[12:], 4)
			if st := m.AccessManagementRegister(0x9024, true, p); st == 0 {
				t.Fatal("unsupported link mode accepted")
			}
			if st := m.AccessManagementRegister(0x9024, false, p); st != 0 || binary.BigEndian.Uint32(p[12:]) != 8 {
				t.Fatal("Ethernet profile changed", st, p)
			}
		}
	}
}
