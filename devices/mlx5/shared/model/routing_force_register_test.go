// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"testing"
)

func TestDMSAdaptiveRoutingForceConfiguration(t *testing.T) {
	m, _ := newTestModel(t)
	m.embedded, m.eswitchManager, m.enabled, m.initialized = true, true, true, true
	create := make([]byte, 64)
	binary.BigEndian.PutUint32(create[16:], 4)
	uid := uint16(mustCommand(t, m, 0xa04, create))
	req := make([]byte, 144)
	binary.BigEndian.PutUint16(req[2:], uid)
	binary.BigEndian.PutUint16(req[6:], 1)
	binary.BigEndian.PutUint16(req[10:], 0x402c)
	req[19], req[23] = 0x20, 0x20
	out := firmware(t, m, 0x805, req, 144)
	if out[0] != 0 || out[19]&0x20 == 0 || out[23]&0x20 != 0 {
		t.Fatal("captured preliminary GET", out[:28])
	}
	copy(req[16:], out[16:])
	binary.BigEndian.PutUint16(req[6:], 0)
	req[23] |= 0x20
	if out = firmware(t, m, 0x805, req, 144); out[0] != 0 {
		t.Fatal("MFT SET", out[:28])
	}
	m.resetResources()
	m.enabled = true
	payload := make([]byte, 128)
	if st := m.AccessManagementRegister(0x402c, false, payload); st != 0 || payload[7]&0x20 == 0 {
		t.Fatal("HCA reload readback", st, payload[:12])
	}
	other, _ := newTestModel(t)
	other.embedded, other.eswitchManager, other.enabled = true, true, true
	clear(payload)
	if st := other.AccessManagementRegister(0x402c, false, payload); st != 0 || payload[7]&0x20 != 0 {
		t.Fatal("neighbor state leaked")
	}
	m.Reset()
	m.enabled = true
	clear(payload)
	if st := m.AccessManagementRegister(0x402c, false, payload); st != 0 || payload[7]&0x20 != 0 {
		t.Fatal("reset default", st)
	}
}
