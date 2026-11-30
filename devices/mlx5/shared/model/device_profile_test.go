// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import "testing"

// Both profiles must coexist in one process without a global device selector.
func TestDeviceProfilesRemainIndependent(t *testing.T) {
	bf, err := New(&memory{})
	if err != nil {
		t.Fatal(err)
	}
	cx, err := NewConnectX9(&memory{})
	if err != nil {
		t.Fatal(err)
	}
	for _, reset := range []bool{false, true} {
		if reset {
			bf.Reset()
			cx.Reset()
		}
		if bf.canManageBoard() || !cx.canManageBoard() {
			t.Fatal("standalone host privilege crossed device profiles")
		}
		if err := cx.ConfigureVFCapacity(1); err == nil {
			t.Fatal("CX9 acquired BF4 VF capacity")
		}
		if err := cx.DeclareVFs(1); err == nil {
			t.Fatal("CX9 acquired BF4 VFs")
		}
		if err := cx.ConfigureSFGeometry(3, 12); err == nil {
			t.Fatal("CX9 acquired configurable BF4 SF geometry")
		}
		if err := bf.ConfigureSFGeometry(3, 12); err != nil {
			t.Fatal(err)
		}
		if cx.SFGeometry().Count != 63 || cx.SFGeometry().LogSizeKiB != 10 {
			t.Fatal("BF4 geometry leaked into CX9")
		}
	}
	for _, m := range []*Model{bf, cx} {
		m.ConfigureFunction(true, true, 9, nil)
		m.ConfigureESwitchManager(true)
		if err := m.DeclareSFs(); err != nil {
			t.Fatal(err)
		}
		m.enabled, m.initialized = true, true
		mustCommand(t, m, 0x113, sfRequest(0x8000, 16))
		mustCommand(t, m, 0x104, sfRequest(0x8000, 16))
		child := m.sfs[0].model
		if child == nil || child.connectX9 != m.connectX9 || child.CanManageFirmware() || child.canManageBoard() {
			t.Fatal("SF failed to inherit its device profile or gained management authority")
		}
	}
}
