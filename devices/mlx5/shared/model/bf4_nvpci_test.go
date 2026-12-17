//go:build !connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/nvconfig"
	"testing"
)

func pciNVRequest(kind uint32, size int) []byte {
	p := make([]byte, 12+size)
	binary.BigEndian.PutUint32(p, uint32(size)|0x030c0200)
	binary.BigEndian.PutUint32(p[4:], kind)
	return p
}
func TestFixedPCIReadbackTracksDeclaredVFAndSFHardware(t *testing.T) {
	m, _ := newTestModel(t)
	m.ConfigureFunction(true, true, 7, nil)
	m.ConfigureESwitchManager(true)
	if err := m.ConfigureVFCapacity(46); err != nil {
		t.Fatal(err)
	}
	if err := m.ConfigureSFGeometry(20, 14); err != nil {
		t.Fatal(err)
	}
	m.ConfigurePCIInventory(true)
	if err := m.DeclareSFs(); err != nil {
		t.Fatal(err)
	}
	m.enabled = true
	global := pciNVRequest(nvconfig.GlobalPCI, 12)
	if st := m.AccessManagementRegister(0x9024, false, global); st != 0 {
		t.Fatal(st)
	}
	if binary.BigEndian.Uint32(global[16:]) != 1<<31|46 {
		t.Fatal("NV capacity differs from declared host", global)
	}
	if st := m.AccessManagementRegister(0x9024, true, global); st != 0 {
		t.Fatal("matching config refused", st)
	}
	binary.BigEndian.PutUint32(global[16:], 1<<31|45)
	if m.AccessManagementRegister(0x9024, true, global) == 0 {
		t.Fatal("NV-only VF reconfiguration accepted")
	}
	for _, kind := range []uint32{nvconfig.PFPCI, nvconfig.PFPCI | 1<<10} {
		p := pciNVRequest(kind, 16)
		if st := m.AccessManagementRegister(0x9024, false, p); st != 0 {
			t.Fatal(st)
		}
		if binary.BigEndian.Uint32(p[12:]) != 14<<24|1<<23|20 || binary.BigEndian.Uint32(p[16:]) != MSIXVectors {
			t.Fatal("NV SF/MSI-X geometry mismatch", p)
		}
		if st := m.AccessManagementRegister(0x9024, true, p); st != 0 {
			t.Fatal("matching SF config refused", st)
		}
		p[15] = 21
		if m.AccessManagementRegister(0x9024, true, p) == 0 {
			t.Fatal("NV-only SF reconfiguration accepted")
		}
	}
	cpu := pciNVRequest(nvconfig.InternalCPU, 16)
	if st := m.AccessManagementRegister(0x9024, false, cpu); st != 0 {
		t.Fatal(st)
	}
	if st := m.AccessManagementRegister(0x9024, true, cpu); st != 0 {
		t.Fatal("matching embedded CPU mode refused", st)
	}
	cpu[15] = 0
	if m.AccessManagementRegister(0x9024, true, cpu) == 0 {
		t.Fatal("CPU mode changed")
	}
	m.embedded = false
	same := pciNVRequest(nvconfig.PFPCI, 16)
	if st := m.AccessManagementRegister(0x9024, false, same); st != 0 {
		t.Fatal(st)
	}
	if m.AccessManagementRegister(0x9024, true, same) == 0 {
		t.Fatal("host elevated NV write authority")
	}
}
