// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"testing"
)

func TestCongestionStatusOwnedManagement(t *testing.T) {
	m, _ := newTestModel(t)
	m.enabled, m.initialized, m.embedded, m.eswitchManager = true, true, true, true
	uid := steeringUID(t, m)
	in := steeringRequest(uid, 16)
	in[11] = 1
	in[12] = 0x80
	ownerStatus(t, m, 0x823, in, 16, 0)
	in[12] = 0
	out := firmware(t, m, 0x822, in, 16)
	if out[0] != 0 || out[12] != 0x80 {
		t.Fatalf("owned readback %x", out)
	}
	// The kernel and owned management context share the same physical policy.
	binary.BigEndian.PutUint16(in[2:], 0)
	out = firmware(t, m, 0x822, in, 16)
	if out[0] != 0 || out[12] != 0x80 {
		t.Fatalf("kernel readback %x", out)
	}
	binary.BigEndian.PutUint16(in[2:], uid+100)
	ownerStatus(t, m, 0x823, in, 16, 3)
	binary.BigEndian.PutUint16(in[2:], uid)
	m.eswitchManager = false
	ownerStatus(t, m, 0x823, in, 16, 3)
	if m.portQoS.RPEnabled != 1 {
		t.Fatal("unauthorized mutation")
	}
}
