//go:build !connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"testing"
)

func TestDPAMemoryMailboxLifecycle(t *testing.T) {
	m, _ := bf4HWSManager(t)
	uid := steeringUID(t, m)
	other := steeringUID(t, m)
	create := hwsRequest(uid, dpa.MemoryObject, 0, 80)
	binary.BigEndian.PutUint32(create[32:], 99)
	ownerStatus(t, m, dpa.CreateObject, create, 16, 5)
	var err error
	m.dpaProcesses, err = dpa.NewProcesses(2, 8, 65536, 131072)
	if err != nil {
		t.Fatal(err)
	}
	process, err := m.dpaProcesses.Create(uid)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.dpaProcesses.BindHeap(uid, process, 99, 0x10000, 65536, 12); err != nil {
		t.Fatal(err)
	}
	object := mustCommand(t, m, dpa.CreateObject, create)
	query := hwsRequest(uid, dpa.MemoryObject, object, 16)
	out := ownerStatus(t, m, dpa.QueryObject, query, 80, 0)
	address := binary.BigEndian.Uint64(out[40:])
	if address != 0x10000 {
		t.Fatal(address)
	}
	if err := m.dpaProcesses.Write(uid, process, address, []byte{1, 2, 3}); err != nil {
		t.Fatal(err)
	}
	ownerStatus(t, m, dpa.QueryObject, hwsRequest(other, dpa.MemoryObject, object, 16), 80, 5)
	destroyUID := make([]byte, 16)
	binary.BigEndian.PutUint16(destroyUID[10:], uid)
	ownerStatus(t, m, 0xa06, destroyUID, 16, 6)
	ownerStatus(t, m, dpa.DestroyObject, query, 16, 0)
	if err := m.dpaProcesses.Read(uid, process, address, make([]byte, 1)); err == nil {
		t.Fatal("mailbox destroy left memory")
	}
	object = mustCommand(t, m, dpa.CreateObject, create)
	m.resetResources()
	if _, _, err := m.dpaProcesses.Status(uid, process); err != dpa.ErrPermission {
		t.Fatal(err)
	}
	// Recreate the user's context; stale allocation IDs must stay inaccessible.
	uid = steeringUID(t, m)
	ownerStatus(t, m, dpa.QueryObject, hwsRequest(uid, dpa.MemoryObject, object, 16), 80, 5)
}
