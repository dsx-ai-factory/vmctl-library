// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"testing"
)

func TestFirmwareReleaseDateFollowsSelectedVersion(t *testing.T) {
	m, _ := newTestModel(t)
	m.enabled = true
	if err := m.ConfigureFirmwareInventory(`[{"psid":"MT_0000001774","version":"82.48.1886","release_date":"2026-08-03"}]`); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		version string
		date    uint32
	}{{"82.48.1886", 0x20260803}, {"82.48.1887", 0}, {"0.0.0", 0}} {
		if err := m.SetFirmware(tc.version, "MT_0000001774"); err != nil {
			t.Fatal(err)
		}
		p := make([]byte, 40)
		p[11] = 1
		p[23] = 16
		if st := m.AccessManagementRegister(0x9061, false, p); st != 0 {
			t.Fatalf("MCQI status=%d", st)
		}
		if got := binary.BigEndian.Uint32(p[36:]); got != tc.date {
			t.Fatalf("%s date=%08x want %08x", tc.version, got, tc.date)
		}
		if (p[24]&0x20 != 0) != (tc.date != 0) {
			t.Fatal("build-time-valid disagrees with date")
		}
	}
}

func TestFirmwareInventoryBaseIdentity(t *testing.T) {
	m, _ := newTestModel(t)
	m.enabled = true
	m.deviceGUID = 0x020000010002
	m.initPort()
	p := make([]byte, 76)
	binary.BigEndian.PutUint32(p, 64)
	binary.BigEndian.PutUint32(p[4:], 2)
	if st := m.AccessManagementRegister(0x9024, false, p); st != 0 {
		t.Fatalf("base identity status=%d", st)
	}
	if got := binary.BigEndian.Uint64(p[12:]); got != m.deviceGUID {
		t.Fatalf("MAC=%x", got)
	}
	if got := binary.BigEndian.Uint64(p[20:]); got != m.deviceGUID {
		t.Fatalf("GUID=%x", got)
	}
	if st := m.AccessManagementRegister(0x9024, true, p); st == 0 {
		t.Fatal("fixed identity accepted write")
	}
}
