// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"testing"
)

func TestManagementRegistersUseExistingFunctionAuthority(t *testing.T) {
	m, _ := newTestModel(t)
	m.enabled = true
	payload := make([]byte, 16)
	payload[0] = 0x80
	if status := m.AccessManagementRegister(0x7004, true, payload); status != 0 || m.hostEndian != 0x80 {
		t.Fatalf("register SET did not reach model: %d", status)
	}
	clear(payload)
	if status := m.AccessManagementRegister(0x7004, false, payload); status != 0 || payload[0] != 0x80 {
		t.Fatalf("register GET did not observe actual model state: %d/%x", status, payload)
	}
	payload[1] = 1
	if status := m.AccessManagementRegister(0x7004, true, payload); status != 7 || m.hostEndian != 0x80 {
		t.Fatal("invalid SET changed state")
	}
	before := append([]byte(nil), payload...)
	if status := m.AccessManagementRegister(0xffff, false, payload); status != 4 || !bytes.Equal(payload, before) {
		t.Fatal("unsupported register accepted or changed payload")
	}
	m.enabled = false
	if status := m.AccessManagementRegister(0x7004, true, payload); status == 0 {
		t.Fatal("disabled function accepted management SET")
	}
	for _, size := range []int{0, 1, 15, 513, 516} {
		if status := m.AccessManagementRegister(0x7004, true, make([]byte, size)); status != 7 {
			t.Fatalf("invalid payload size %d accepted", size)
		}
	}
}
