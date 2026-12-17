// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"testing"
)

func TestCapturedROCEACCLToolsRegister(t *testing.T) {
	models := [2]*Model{}
	for plane := range models {
		m, _ := newTestModel(t)
		m.ConfigureFunction(true, true, 7, nil)
		m.ConfigureESwitchManager(true)
		if err := m.ConfigurePlane(uint8(plane)); err != nil {
			t.Fatal(err)
		}
		m.enabled, m.initialized = true, true
		models[plane] = m
	}
	m := models[0]
	create := make([]byte, 64)
	binary.BigEndian.PutUint32(create[16:], 4)
	uid := uint16(mustCommand(t, m, 0xa04, create))
	// MFT fwctl uses an allocated tools UID and a 128-byte ROCE_ACCL payload.
	req := make([]byte, 144)
	binary.BigEndian.PutUint16(req[2:], uid)
	binary.BigEndian.PutUint16(req[10:], 0x402c)
	req[18], req[22] = 1, 1
	if out := firmware(t, m, 0x805, req, 144); out[0] != 0 {
		t.Fatalf("captured ROCE_ACCL set rejected: %x", out[:16])
	}
	binary.BigEndian.PutUint16(req[6:], 1)
	if out := firmware(t, m, 0x805, req, 144); out[0] != 0 || out[22] != 1 || out[18]&1 == 0 {
		t.Fatalf("MFT readback: %x", out[:24])
	}
	payload := make([]byte, 128)
	if st := models[1].AccessManagementRegister(0x402c, false, payload); st != 0 || payload[6] != 0 {
		t.Fatal("neighbor plane changed", st, payload[:8])
	}
	payload[2], payload[6] = 0, 0
	if st := m.AccessManagementRegister(0x402c, true, payload); st != 0 {
		t.Fatal("masked write rejected", st)
	}
	m.resetResources()
	m.enabled = true
	clear(payload)
	if st := m.AccessManagementRegister(0x402c, false, payload); st != 0 || payload[6] != 1 {
		t.Fatal("HCA reload/masked write lost state", st, payload[:8])
	}
	// Wrong UID, role, selector, and reserved data cannot mutate the field.
	for _, kind := range []string{"uid", "host", "vf", "sf", "selector", "reserved", "short"} {
		t.Run(kind, func(t *testing.T) {
			other, _ := newTestModel(t)
			other.enabled, other.initialized, other.embedded, other.eswitchManager = true, true, true, true
			in := make([]byte, 144)
			binary.BigEndian.PutUint16(in[10:], 0x402c)
			in[18], in[22] = 1, 1
			switch kind {
			case "uid":
				in[3] = 9
			case "host":
				other.embedded = false
			case "vf":
				other.parent = m
			case "sf":
				other.sf = &subfunction{}
			case "selector":
				in[19] = 4
			case "reserved":
				in[23] = 4
			case "short":
				in = in[:143]
			}
			if out := firmware(t, other, 0x805, in, 144); out[0] == 0 {
				t.Fatal("invalid ROCE_ACCL write accepted")
			}
		})
	}
	m.Reset()
	m.enabled = true
	clear(payload)
	if st := m.AccessManagementRegister(0x402c, false, payload); st != 0 || payload[6] != 0 {
		t.Fatal("physical reset lost factory default", st, payload[:8])
	}
}

func TestMFTReadModifyWriteAdaptiveRetry(t *testing.T) {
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
	if out[0] != 0 || out[19]&1 == 0 || out[18]&1 == 0 {
		t.Fatal("query did not advertise implemented selectors", out[:24])
	}
	// MFT copies the queried selectors and changes the requested value.
	copy(req[16:], out[16:])
	binary.BigEndian.PutUint16(req[6:], 0)
	req[23] |= 1
	if out = firmware(t, m, 0x805, req, 144); out[0] != 0 || !m.AdaptiveRetransmission() {
		t.Fatal("read/modify/write lost adaptive enable")
	}
	binary.BigEndian.PutUint16(req[6:], 1)
	if out = firmware(t, m, 0x805, req, 144); out[0] != 0 || out[23]&1 == 0 {
		t.Fatal("adaptive readback")
	}
}
