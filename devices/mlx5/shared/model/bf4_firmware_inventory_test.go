//go:build !connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"testing"
)

func TestFirmwareInventoryUsesExistingRegisterAuthority(t *testing.T) {
	m, _ := newTestModel(t)
	m.enabled = true
	if err := m.SetFirmware("82.48.1886", "MT_0000001774"); err != nil {
		t.Fatal(err)
	}
	p := make([]byte, 160)
	if st := m.AccessManagementRegister(0x9020, false, p); st != 0 || string(p[48:61]) != "MT_0000001774" || binary.BigEndian.Uint32(p[76:]) != 1886 {
		t.Fatalf("MFT MGIR %d %x", st, p)
	}
	in, out := make([]byte, 176), make([]byte, 176)
	binary.BigEndian.PutUint16(in[6:], 1)
	binary.BigEndian.PutUint16(in[10:], 0x9020)
	if err := m.accessRegister(in, out); err != nil || out[0] != 0 || string(out[64:77]) != "MT_0000001774" {
		t.Fatalf("kernel MGIR differs: %v %x", err, out)
	}
	if st := m.AccessManagementRegister(0x9062, true, make([]byte, 32)); st == 0 {
		t.Fatal("read-only inventory accepted update handle acquisition")
	}
	if st := m.AccessManagementRegister(0x9063, true, make([]byte, 32)); st == 0 {
		t.Fatal("read-only inventory accepted image bytes")
	}
}
