// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"testing"
)

func TestMFTReadModifyWriteTxWindow(t *testing.T) {
	m, _ := newTestModel(t)
	m.embedded, m.eswitchManager, m.enabled, m.initialized = true, true, true, true
	create := make([]byte, 64)
	binary.BigEndian.PutUint32(create[16:], 4)
	uid := uint16(mustCommand(t, m, 0xa04, create))
	req := make([]byte, 144)
	binary.BigEndian.PutUint16(req[2:], uid)
	binary.BigEndian.PutUint16(req[6:], 1)
	binary.BigEndian.PutUint16(req[10:], 0x402c)
	out := firmware(t, m, 0x805, req, 144)
	if out[0] != 0 || out[19]&2 == 0 || out[18]&1 == 0 {
		t.Fatal("query did not advertise implemented selectors", out[:24])
	}
	// MFT copies the queried selectors and changes the requested value.
	copy(req[16:], out[16:])
	binary.BigEndian.PutUint16(req[6:], 0)
	req[23] |= 2
	if out = firmware(t, m, 0x805, req, 144); out[0] != 0 || !m.TxWindow() {
		t.Fatal("read/modify/write lost Tx Window enable")
	}
	binary.BigEndian.PutUint16(req[6:], 1)
	if out = firmware(t, m, 0x805, req, 144); out[0] != 0 || out[23]&2 == 0 {
		t.Fatal("Tx Window readback")
	}
}
