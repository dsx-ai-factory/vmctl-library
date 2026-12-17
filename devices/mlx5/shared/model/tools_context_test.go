// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"testing"
)

func TestToolsContextIsBoundedRegisterScopeAndRevocable(t *testing.T) {
	m, _ := newTestModel(t)
	m.ConfigureFunction(true, true, 7, nil)
	m.enabled, m.initialized = true, true
	create := make([]byte, 64)
	binary.BigEndian.PutUint32(create[16:], 4)
	uid := uint16(mustCommand(t, m, 0xa04, create))
	if !m.toolsContexts[uid] {
		t.Fatal("tools security label lost")
	}
	req := make([]byte, 1040)
	binary.BigEndian.PutUint16(req, 0x805)
	binary.BigEndian.PutUint16(req[2:], uid)
	binary.BigEndian.PutUint16(req[6:], 1)
	binary.BigEndian.PutUint16(req[10:], 0x9020)
	out := make([]byte, 1040)
	m.dispatch(req, out)
	if out[0] != 0 {
		t.Fatal("tools register query rejected", out[0])
	}
	// MFT sends the exact 8-byte MNVQC payload through fwctl, unlike
	// transports that pad management requests to at least 32 total bytes.
	nvqc := make([]byte, 24)
	binary.BigEndian.PutUint16(nvqc, 0x805)
	binary.BigEndian.PutUint16(nvqc[2:], uid)
	binary.BigEndian.PutUint16(nvqc[6:], 1)
	binary.BigEndian.PutUint16(nvqc[10:], 0x9030)
	nvqcOut := make([]byte, 24)
	m.dispatch(nvqc, nvqcOut)
	if nvqcOut[0] != 0 {
		t.Fatal("exact-size fwctl MNVQC probe rejected", nvqcOut[0])
	}
	// MFRL truthfully advertises no in-band reset; SET remains unsupported.
	binary.BigEndian.PutUint16(nvqc[10:], 0x9028)
	resetOut := make([]byte, 24)
	m.dispatch(nvqc, resetOut)
	if resetOut[0] != 0 || !allZero(resetOut[16:]) {
		t.Fatal("reset capabilities invented or query rejected", resetOut)
	}
	binary.BigEndian.PutUint16(nvqc[6:], 0)
	m.dispatch(nvqc, resetOut)
	if resetOut[0] == 0 {
		t.Fatal("unsupported reset command accepted")
	}
	// DMS RP enable policy uses a tools context; it remains physical-port
	// management, without granting data-plane resource allocation.
	cc := steeringRequest(uid, 16)
	cc[11], cc[12] = 1, 0x80
	ownerStatus(t, m, 0x823, cc, 16, 3) // Board access alone is insufficient.
	m.eswitchManager = true
	ownerStatus(t, m, 0x823, cc, 16, 0)
	cc[12] = 0
	if out := firmware(t, m, 0x822, cc, 16); out[0] != 0 || out[12] != 0x80 {
		t.Fatalf("tools RP enable readback %x", out)
	}
	ownerStatus(t, m, 0x823, cc, 16, 0)
	if m.portQoS.RPEnabled != 0 {
		t.Fatal("tools RP disable lost")
	}
	pd := make([]byte, 16)
	binary.BigEndian.PutUint16(pd, 0x800)
	binary.BigEndian.PutUint16(pd[2:], uid)
	out = make([]byte, 16)
	m.dispatch(pd, out)
	if out[0] == 0 {
		t.Fatal("tools context allocated data-plane resource")
	}
	destroy := make([]byte, 16)
	binary.BigEndian.PutUint16(destroy[10:], uid)
	mustCommand(t, m, 0xa06, destroy)
	binary.BigEndian.PutUint16(req, 0x805)
	out = make([]byte, 1040)
	m.dispatch(req, out)
	if out[0] == 0 {
		t.Fatal("destroyed tools UID retained access")
	}
	normal := uint16(mustCommand(t, m, 0xa04, make([]byte, 64)))
	binary.BigEndian.PutUint16(req[2:], normal)
	out = make([]byte, 1040)
	m.dispatch(req, out)
	if out[0] == 0 {
		t.Fatal("ordinary DEVX UID gained management register scope")
	}
}
func TestRestrictedHostDoesNotAdvertiseToolsContext(t *testing.T) {
	m, _ := newTestModel(t)
	m.ConfigureFunction(false, true, 7, nil)
	if get(m.caps[:], "cmd_hca_cap", "uctx_cap") != 0 {
		t.Fatal("managed host advertised board management")
	}
	m.enabled, m.initialized = true, true
	p := make([]byte, 64)
	binary.BigEndian.PutUint16(p, 0xa04)
	binary.BigEndian.PutUint32(p[16:], 4)
	out := make([]byte, 16)
	m.dispatch(p, out)
	if out[0] == 0 {
		t.Fatal("managed host allocated tools context")
	}
}
