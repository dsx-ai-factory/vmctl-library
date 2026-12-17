//go:build !connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package model

import "testing"

func TestResourceLimitsVFInheritance(t *testing.T) {
	m, mem := newTestModel(t)
	configureTestResourceLimits(t, m, map[string]string{"max_cq": "16", "max_stc": "32"})
	if err := m.DeclareVFs(1); err != nil {
		t.Fatal(err)
	}
	m.vfEnabled[0] = true
	child, err := m.NewVF(0, mem)
	if err != nil {
		t.Fatal(err)
	}
	child.Reset()
	if child.objectLimit(0x400) != 16 || child.steeringCapacity(hwsSTC) != 32 {
		t.Fatal("VF lost inherited resource limits")
	}
}
