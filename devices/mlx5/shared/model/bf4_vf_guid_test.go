// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

//go:build !connectx9

package model

import (
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/functioncontrol"
	"testing"
)

func vfGUIDRequest(n uint16, selector uint32, node, port uint64) []byte {
	in := make([]byte, 512)
	in[8] = 0x80
	binary.BigEndian.PutUint16(in[10:], n)
	binary.BigEndian.PutUint32(in[12:], selector)
	set(in[256:], "nic_vport_context", "node_guid", node)
	set(in[256:], "nic_vport_context", "port_guid", port)
	return in
}
func TestVFIdentityVendorGUIDBeforeMAC(t *testing.T) {
	m, _ := bf4HWSManager(t)
	m.hostVFMax = 46
	m.hostFactoryMAC = [6]byte{2, 3, 4, 5, 6, 7}
	pf, mem := newTestModel(t)
	if err := pf.DeclareVFs(46); err != nil {
		t.Fatal(err)
	}
	m.SetVFGUIDPublisher(pf.SetVFDefaultGUID)
	m.SetVFMACPublisher(pf.SetVFDefaultMAC)
	const node = uint64(0x1a5c03fffe6070a4)
	if out := firmware(t, m, 0x755, vfGUIDRequest(1, 0x200, node, 0), 16); out[0] != 0 {
		t.Fatalf("captured vendor node GUID command failed: %x", out)
	}
	mac := [6]byte{0x1a, 0x5c, 3, 0x60, 0x70, 0xa4}
	if out := firmware(t, m, 0x755, vfMACRequest(1, mac), 16); out[0] != 0 {
		t.Fatal(out)
	}
	query := make([]byte, 16)
	query[8] = 0x80
	query[11] = 1
	check := func() {
		t.Helper()
		out := firmware(t, m, 0x754, query, 272)
		if out[0] != 0 || get(out[16:], "nic_vport_context", "node_guid") != node || [6]byte(out[262:268]) != mac {
			t.Fatalf("identity readback: %x", out)
		}
	}
	check()
	m.SetRemoteVF(1, functioncontrol.VportSnapshot{}, false, nil)
	check()
	pf.enabled, pf.initialized, pf.vfEnabled[0] = true, true, true
	vf, err := pf.NewVF(0, mem)
	if err != nil {
		t.Fatal(err)
	}
	if get(vf.port.context[:], "nic_vport_context", "node_guid") != node {
		t.Fatal("new VF lost configured node GUID")
	}
	vf.Reset()
	if get(vf.port.context[:], "nic_vport_context", "node_guid") != node {
		t.Fatal("VF reset lost GUID")
	}
	// Port GUID and zero node GUID remain independent explicit fields.
	if out := firmware(t, m, 0x755, vfGUIDRequest(1, 0x300, 0, 123), 16); out[0] != 0 {
		t.Fatal(out)
	}
	vf.enabled = false
	if out := firmware(t, vf, opEnableHCA, make([]byte, 16), 16); out[0] != 0 || get(vf.port.context[:], "nic_vport_context", "node_guid") != 0 || get(vf.port.context[:], "nic_vport_context", "port_guid") != 123 {
		t.Fatal("HCA enable did not latch GUID defaults", out)
	}
	for _, mutate := range []func([]byte){func(in []byte) { in[3] = 1 }, func(in []byte) { in[20] = 1 }, func(in []byte) { in[11] = 47 }, func(in []byte) { in[502] = 2 }, func(in []byte) { binary.BigEndian.PutUint32(in[12:], 0x400) }} {
		in := vfGUIDRequest(1, 0x200, node, 0)
		mutate(in)
		if out := firmware(t, m, 0x755, in, 16); out[0] == 0 {
			t.Fatal("invalid GUID write accepted")
		}
	}
	if pf.vfDefaultGUID[1].Fields != 0 || m.hostFactoryMAC != [6]byte{2, 3, 4, 5, 6, 7} {
		t.Fatal("GUID update escaped slot")
	}
}
