//go:build !connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"testing"
)

func TestBF4VF46LifecycleAndResourceIsolation(t *testing.T) {
	pf, mem := newTestModel(t)
	if err := pf.DeclareVFs(46); err != nil {
		t.Fatal(err)
	}
	pf.enabled, pf.initialized = true, true
	var count uint16
	pf.SetVFInventoryPublisher(func(n uint16) { count = n })
	for fn := uint16(1); fn <= 46; fn++ {
		out := make([]byte, 16)
		pf.setVFEnabled(fn, true, out)
		if out[0] != 0 {
			t.Fatal(fn, out)
		}
	}
	first, err := pf.NewVF(0, mem)
	if err != nil {
		t.Fatal(err)
	}
	second, err := pf.NewVF(45, mem)
	if err != nil {
		t.Fatal(err)
	}
	if count != 46 || first == second || first.port.mac == second.port.mac {
		t.Fatal("VF inventory/identity mismatch", count)
	}
	if _, err := pf.NewVF(46, mem); err == nil {
		t.Fatal("47th VF attached")
	}
	if _, err := pf.NewVF(0, mem); err == nil {
		t.Fatal("duplicate VF attached")
	}
	for _, vf := range []*Model{first, second} {
		vf.enabled, vf.initialized = true, true
		caps := vf.maximumCaps()
		if vf.canManageBoard() || get(caps[:], "cmd_hca_cap", "uctx_cap") != 0 {
			t.Fatal("VF gained board management")
		}
		if out := firmware(t, vf, opAllocSF, sfRequest(SFBaseID, 16), 16); out[0] == 0 {
			t.Fatal("VF allocated SF")
		}
	}
	a := mustCommand(t, first, 0x800, make([]byte, 16))
	b := mustCommand(t, second, 0x800, make([]byte, 16))
	if a != b || len(pf.resources) != 0 || &first.resources == &second.resources {
		t.Fatal("independent resource namespaces lost")
	}
	out := make([]byte, 16)
	pf.setVFEnabled(1, false, out)
	if out[0] != 6 {
		t.Fatal("attached VF disabled")
	}
	first.Close()
	if count != 46 {
		t.Fatal("withdrew all inventory while VF remained")
	}
	second.Close()
	if count != 0 {
		t.Fatal("closed VFs still reported")
	}
	clear(out)
	pf.setVFEnabled(1, false, out)
	if out[0] != 0 {
		t.Fatal(out)
	}
	if first.functionAvailable() {
		t.Fatal("closed VF retains function grant")
	}
	pf.Reset()
	if _, err := pf.NewVF(0, mem); err == nil {
		t.Fatal("reset retained VF enable")
	}
}
