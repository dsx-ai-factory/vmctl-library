// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
//go:build !connectx9

package model

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func vuidQuery(t *testing.T, m *Model, vhca uint16) []byte {
	t.Helper()
	in := make([]byte, 16)
	binary.BigEndian.PutUint16(in[14:], vhca)
	return firmware(t, m, 0xb22, in, 192)
}
func vuidString(out []byte) string { return string(bytes.TrimRight(out[64:], "\x00")) }

func TestQueryVUID(t *testing.T) {
	m, _ := newTestModel(t)
	m.ConfigureFunction(true, true, 0x020000049301, nil)
	m.hostFactoryMAC = [6]byte{2, 0, 0, 4, 0x93, 1}
	m.eswitchManager = true
	m.enabled = true
	m.userContexts[3] = true
	caps := m.general2Caps()
	if caps[18]&0x20 == 0 {
		t.Fatal("QUERY_VUID capability absent")
	}
	out := vuidQuery(t, m, 1)
	if out[0] != 0 || binary.BigEndian.Uint16(out[62:64]) != 1 || vuidString(out) != "VM020000049301MLNXS0D0F0" {
		t.Fatalf("host slot VUID: %x", out)
	}
	if got := vuidQuery(t, m, 2); got[0] != 0 || vuidString(got) == vuidString(out) {
		t.Fatalf("ECPF VUID: %x", got)
	}
	m.SetMAC([6]byte{2, 1, 2, 3, 4, 5})
	if got := vuidQuery(t, m, 1); !bytes.Equal(got, out) {
		t.Fatal("mutable MAC changed factory identity")
	}
	for _, tc := range []struct {
		name string
		edit func([]byte)
		size int
	}{
		{"foreign owner", func(b []byte) { b[3] = 9 }, 192},
		{"foreign plane", func(b []byte) { b[15] = 3 }, 192},
		{"missing function", func(b []byte) { b[15] = 99 }, 192},
		{"reserved", func(b []byte) { b[8] = 1 }, 192},
		{"direct data", func(b []byte) { b[12] = 0x40 }, 192},
		{"short output", func(b []byte) {}, 191},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := make([]byte, 16)
			in[15] = 1
			tc.edit(in)
			got := firmware(t, m, 0xb22, in, tc.size)
			if got[0] == 0 || !allZero(got[16:]) {
				t.Fatalf("invalid query disclosed identity: %x", got)
			}
		})
	}
	m.enabled = false
	if got := vuidQuery(t, m, 1); got[0] != 4 {
		t.Fatalf("disabled: %x", got)
	}
}

func TestQueryVUIDHostAndVFIsolation(t *testing.T) {
	pf, mem := newTestModel(t)
	pf.ConfigureFunction(false, false, 0x020000049301, nil)
	if err := pf.DeclareVFs(2); err != nil {
		t.Fatal(err)
	}
	pf.enabled, pf.initialized, pf.vfEnabled[0] = true, true, true
	vf, err := pf.NewVF(0, mem)
	if err != nil {
		t.Fatal(err)
	}
	vf.enabled = true
	got := vuidQuery(t, vf, 17)
	if got[0] != 0 || vuidString(got) != "VM020000049301MLNXS0D0F0VF0" {
		t.Fatalf("VF identity: %x", got)
	}
	if other := vuidQuery(t, pf, 17); !bytes.Equal(other, got) {
		t.Fatal("PF/VF identity mismatch")
	}
	for _, id := range []uint16{1, 2, 18, 3} {
		if out := vuidQuery(t, vf, id); out[0] == 0 {
			t.Fatalf("VF queried foreign VHCA %d", id)
		}
	}
	pf.vfEnabled[0] = false
	if out := vuidQuery(t, pf, 17); out[0] == 0 {
		t.Fatal("disabled VF still discoverable")
	}
}

func TestQueryVUIDManagerTopologyAndRestore(t *testing.T) {
	m, mem := newTestModel(t)
	m.ConfigureFunction(true, true, 0x020000049301, nil)
	if err := m.ConfigurePlane(1); err != nil {
		t.Fatal(err)
	}
	if err := m.ConfigureVFCapacity(2); err != nil {
		t.Fatal(err)
	}
	m.eswitchManager = true
	m.hostFactoryMAC = [6]byte{2, 0, 0, 4, 0x93, 0x41}
	m.remoteVFCount = 2
	m.vfVports[1] = &vfVport{present: true}
	m.enabled = true
	m.caps = m.maximumCaps()
	expected := vuidQuery(t, m, 81)
	if expected[0] != 0 || vuidString(expected) != "VM020000049301MLNXS0D0F1VF0" {
		t.Fatalf("plane-1 VF: %x", expected)
	}
	for _, id := range []uint16{1, 2, 17, 82} {
		if got := vuidQuery(t, m, id); got[0] == 0 {
			t.Fatalf("foreign/unobserved VHCA %d accepted", id)
		}
	}
	data, err := m.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	restored := checkpointTarget(t, m, mem)
	if err := restored.Deserialize(data); err != nil {
		t.Fatal(err)
	}
	if got := vuidQuery(t, restored, 81); !bytes.Equal(got, expected) {
		t.Fatalf("identity changed after restore: %x", got)
	}
	restored.vfVports[1].present = false
	if got := vuidQuery(t, restored, 81); got[0] == 0 {
		t.Fatal("detached VF still discoverable")
	}
}
