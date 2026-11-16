// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

//go:build !connectx9

package model

import (
	"encoding/binary"
	"testing"
)

func TestKernelSharedHWSDefaultTable(t *testing.T) {
	m, _ := bf4HWSManager(t)
	in := steeringRequest(sharedSteeringUID, 64)
	in[16] = 4
	in[24] = 0xc0
	in[25] = 254
	in[26] = 0x80
	id := mustCommand(t, m, 0x930, in)
	if ft := m.tables[id]; !ft.rtc || ft.owner != sharedSteeringUID || ft.kind != 4 || ft.context[0] != 0xc0 {
		t.Fatal("shared RTC descriptor not retained")
	}
	// The HWS library's other commands use UID0. Connect the miss to its
	// ordinary terminal FDB table without changing the shared table's identity.
	miss := steeringRequest(0, 64)
	miss[16] = 4
	miss[25] = 255
	missID := mustCommand(t, m, 0x930, miss)
	mod := steeringRequest(0, 64)
	mod[16] = 4
	mod[15] = 1
	binary.BigEndian.PutUint32(mod[20:], id)
	mod[24] = 1
	binary.BigEndian.PutUint32(mod[28:], missID)
	ownerStatus(t, m, 0x93c, mod, 16, 0)
	if m.tables[id].owner != sharedSteeringUID || get32(m.tables[id].context, "flow_table_context", "table_miss_id") != missID {
		t.Fatal("kernel miss connection not applied")
	}
	foreign := steeringUID(t, m)
	binary.BigEndian.PutUint16(mod[2:], foreign)
	ownerStatus(t, m, 0x93c, mod, 16, 3)
	root := steeringRequest(sharedSteeringUID, 64)
	root[16] = 4
	binary.BigEndian.PutUint32(root[20:], id)
	ownerStatus(t, m, 0x92f, root, 16, 3)
	leaf := hwsRequest(sharedSteeringUID, hwsDefiner, 0, 144)
	leaf[35] = 61
	ownerStatus(t, m, 0xa00, leaf, 16, 3)
	// Kernel root connection and reference lifetime remain real state.
	clear(root[2:4])
	ownerStatus(t, m, 0x92f, root, 16, 0)
	destroy := steeringRequest(0, 64)
	destroy[16] = 4
	binary.BigEndian.PutUint32(destroy[20:], id)
	ownerStatus(t, m, 0x931, destroy, 16, 0)
	if m.fdbRoot != 0 {
		t.Fatal("destroyed shared root retained")
	}
	if m.tables[id] != nil {
		t.Fatal("shared table not destroyed")
	}
	plain, _ := newTestModel(t)
	plain.enabled, plain.initialized = true, true
	ownerStatus(t, plain, 0x930, in, 16, 3)
	for _, at := range []int{9, 17, 23, 28, 48, 63} {
		bad := append([]byte(nil), in...)
		bad[at] = 1
		ownerStatus(t, m, 0x930, bad, 16, 3)
	}
}
