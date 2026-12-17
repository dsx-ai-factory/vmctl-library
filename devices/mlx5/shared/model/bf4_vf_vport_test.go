//go:build !connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/functioncontrol"
	"testing"
)

func TestVFViewsDoNotOverwritePFPolicyOrForeignFunctionIdentity(t *testing.T) {
	m, _ := newTestModel(t)
	m.ConfigureFunction(true, true, 7, nil)
	m.ConfigureESwitchManager(true)
	if err := m.ConfigureVFCapacity(46); err != nil {
		t.Fatal(err)
	}
	m.enabled, m.initialized, m.hostEnabled = true, true, true
	if err := m.ConfigureHostMAC([6]byte{2, 1, 2, 3, 4, 5}); err == nil {
		t.Fatal("late host identity accepted")
	}
	m.hostFactoryMAC = [6]byte{2, 1, 2, 3, 4, 5}
	if err := m.SetRemoteVFInventory(46, 46); err != nil {
		t.Fatal(err)
	}
	for _, number := range []uint16{1, 46} {
		v := functioncontrol.VportSnapshot{CapsValid: true, Admin: 2, Up: true}
		set(v.CurrentCaps[:], "cmd_hca_cap", "vhca_id", uint64(16+number))
		if err := m.SetRemoteVF(number, v, true, nil); err != nil {
			t.Fatal(err)
		}
	}
	var target uint16
	m.SetVFAdminPublisher(func(number uint16, admin byte) {
		if admin != 0 {
			t.Fatal(admin)
		}
		target = number
	})
	req := make([]byte, 16)
	req[8] = 0x80
	binary.BigEndian.PutUint16(req[10:], 46)
	binary.BigEndian.PutUint16(req[6:], 1)
	out := firmware(t, m, 0x751, req, 16)
	if out[0] != 0 || target != 46 || m.remoteAdmin == 0 || m.vfVports[1].admin == 0 {
		t.Fatal("per-function policy leaked", out, target)
	}
	clear(req[6:8])
	out = firmware(t, m, 0x100, req, 4112)
	if out[0] != 0 || get(out[16:], "cmd_hca_cap", "vhca_id") != 62 {
		t.Fatal("VF max identity", out[:32])
	}
	binary.BigEndian.PutUint16(req[6:], 1)
	out = firmware(t, m, 0x100, req, 4112)
	if out[0] != 0 || get(out[16:], "cmd_hca_cap", "vhca_id") != 62 {
		t.Fatal("VF observed identity")
	}
	binary.BigEndian.PutUint16(req[10:], 47)
	out = firmware(t, m, 0x100, req, 4112)
	if out[0] == 0 {
		t.Fatal("unconfigured foreign function accepted")
	}
	if m.remoteVFNumber != 0 || m.hostFactoryMAC != [6]byte{2, 1, 2, 3, 4, 5} {
		t.Fatal("temporary VF view leaked into PF")
	}
}
