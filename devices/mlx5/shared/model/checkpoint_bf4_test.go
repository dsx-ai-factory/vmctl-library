//go:build !connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/functioncontrol"
	"testing"
)

func TestCheckpointBF4VFTopologyUsesFreshDMA(t *testing.T) {
	pf, mem := newTestModel(t)
	pf.ConfigureFunction(false, true, 9, nil)
	if err := pf.DeclareVFs(16); err != nil {
		t.Fatal(err)
	}
	pf.initialized, pf.enabled = true, true
	pf.vfEnabled[0], pf.vfEnabled[7] = true, true
	pf.vfDefaultMAC[7] = [6]byte{2, 0, 0, 4, 0x80, 8}
	vf, err := pf.NewVF(7, mem)
	if err != nil {
		t.Fatal(err)
	}
	vf.queue, vf.initialized = 0x1234000, true
	pfData, err := pf.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	vfData, err := vf.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	freshMem := &memory{data: make([]byte, 1<<20)}
	restored := checkpointTarget(t, pf, freshMem)
	if err := restored.Deserialize(pfData); err != nil {
		t.Fatal(err)
	}
	if restored.vfs[7] != nil {
		t.Fatal("PF snapshot captured a VF DMA model")
	}
	if !restored.vfEnabled[7] || restored.vfEnabled[6] || restored.vfLimit != 16 {
		t.Fatal("VF enablement lost")
	}
	child, err := restored.NewVF(7, freshMem)
	if err != nil {
		t.Fatal(err)
	}
	if err := child.Deserialize(vfData); err != nil {
		t.Fatal(err)
	}
	if child.parent != restored || child.memory != freshMem || child.queue != 0x1234000 || !child.initialized || child.port.mac != pf.vfDefaultMAC[7] {
		t.Fatal("VF state or attachment binding lost")
	}
	if _, err := restored.NewVF(7, freshMem); err == nil {
		t.Fatal("duplicate VF allowed")
	}
	if _, err := restored.NewVF(6, freshMem); err == nil {
		t.Fatal("disabled VF allowed")
	}
}

func TestCheckpointBF4ManagerPreservesVFPolicyAndRebindsLinks(t *testing.T) {
	m, mem := newTestModel(t)
	m.ConfigureFunction(true, true, 9, nil)
	if err := m.ConfigureVFCapacity(16); err != nil {
		t.Fatal(err)
	}
	m.remoteVFCount = 8
	m.vfVports[8] = &vfVport{admin: 0, mac: [6]byte{2, 0, 0, 4, 0x80, 8}, present: true, snapshot: functioncontrol.VportSnapshot{Admin: 2, Up: true}, link: &testLink{}}
	data, err := m.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	restored := checkpointTarget(t, m, mem)
	link := &testLink{}
	restored.RebindCheckpointVFLinks(func(number uint16) PacketLink {
		if number != 8 {
			t.Fatalf("unexpected VF link %d", number)
		}
		return link
	})
	if err := restored.Deserialize(data); err != nil {
		t.Fatal(err)
	}
	view := restored.vfVports[8]
	if view.link != link || view.admin != 0 || view.mac != m.vfVports[8].mac || !view.present || restored.remoteVFCount != 8 {
		t.Fatal("VF policy, inventory or fresh link lost")
	}
}
