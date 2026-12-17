// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/mpesw"
	"testing"
)

type testMultiportBackend struct {
	ready, active bool
	resets        int
}

func (b *testMultiportBackend) Ready() bool        { return b.ready }
func (b *testMultiportBackend) Activate(bool) byte { b.active = true; return 0 }
func (b *testMultiportBackend) Deactivate() byte   { b.active = false; return 0 }
func (b *testMultiportBackend) Reset()             { b.active = false; b.resets++ }
func multiportRequest(op uint16, uid uint16) []byte {
	in := make([]byte, 16)
	binary.BigEndian.PutUint16(in[2:], uid)
	if op == mpesw.Create {
		in[8], in[10] = 0x80, 2
	}
	return in
}
func TestMultiportControlOwnershipAndReset(t *testing.T) {
	m, _ := newTestModel(t)
	if m.connectX9 {
		t.Skip("BF4-only staged control")
	}
	m.ConfigureFunction(true, true, 0x020000041001, nil)
	m.ConfigureESwitchManager(true)
	b := &testMultiportBackend{ready: true}
	if err := m.ConfigureMultiportControl(b); err != nil {
		t.Fatal(err)
	}
	if err := m.ConfigureMultiportControl(b); err == nil {
		t.Fatal("backend replaced")
	}
	caps := m.maximumCaps()
	for _, name := range []string{"num_lag_ports", "lag_master", "create_lag_when_not_master_up"} {
		if get(caps[:], "cmd_hca_cap", name) != 0 {
			t.Fatalf("staged control advertised %s", name)
		}
	}
	assert := func(op, uid uint16, status byte) []byte {
		t.Helper()
		out := firmware(t, m, op, multiportRequest(op, uid), 16)
		if out[0] != status {
			t.Fatalf("op%#x uid%d status%#x want%#x", op, uid, out[0], status)
		}
		return out
	}
	assert(mpesw.Create, 0, 4)
	m.enabled, m.initialized = true, true
	m.userContexts[7] = true
	assert(mpesw.Create, 7, 3)
	assert(mpesw.Query, 8, 3)
	assert(mpesw.Create, 0, 0)
	assert(mpesw.Query, 7, 0)
	assert(mpesw.Destroy, 7, 3)
	if !b.active {
		t.Fatal("userspace destroyed kernel LAG")
	}
	m.resetResources()
	if b.active || b.resets != 1 {
		t.Fatal("resource reset retained LAG")
	}
	assert(mpesw.Create, 0, 0)
	m.Reset()
	if b.active || b.resets != 2 || m.multiport == nil {
		t.Fatal("reset must revoke forwarding and retain backend binding")
	}
	m.enabled, m.initialized = true, true
	assert(mpesw.Create, 0, 0)
	assert(mpesw.Destroy, 0, 0)
}
func TestMultiportControlConfigurationGuards(t *testing.T) {
	for _, test := range []struct {
		name      string
		configure func(*Model)
	}{
		{"host", func(m *Model) { m.ConfigureFunction(false, true, 1, nil) }},
		{"nonmanager", func(m *Model) { m.ConfigureFunction(true, true, 1, nil) }},
		{"sibling", func(m *Model) {
			_ = m.ConfigurePlane(1)
			m.ConfigureFunction(true, true, 1, nil)
			m.ConfigureESwitchManager(true)
		}},
		{"enabled", func(m *Model) {
			m.ConfigureFunction(true, true, 1, nil)
			m.ConfigureESwitchManager(true)
			m.enabled = true
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			m, _ := newTestModel(t)
			test.configure(m)
			if err := m.ConfigureMultiportControl(&testMultiportBackend{}); err == nil {
				t.Fatal("unauthorized configuration accepted")
			}
			if out := firmware(t, m, mpesw.Create, multiportRequest(mpesw.Create, 0), 16); out[0] != 2 {
				t.Fatalf("unconfigured control accepted: %x", out)
			}
		})
	}
}
