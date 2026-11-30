// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"testing"
)

func TestDPAOutboxMailboxResources(t *testing.T) {
	m, mem, uid, _, _, key, _, _ := counterASOFixture(t)
	raw := mailboxDPAImage()
	if err := mem.Write(0x60000, raw); err != nil {
		t.Fatal(err)
	}
	create := hwsRequest(uid, dpa.ProcessObject, 0, 272)
	binary.BigEndian.PutUint32(create[32:], key)
	binary.BigEndian.PutUint32(create[36:], uint32(len(raw)))
	binary.BigEndian.PutUint64(create[40:], 0x100000000)
	pid := mustCommand(t, m, dpa.CreateObject, create)
	uarCreate := hwsRequest(uid, dpa.UARObject, 0, 80)
	binary.BigEndian.PutUint32(uarCreate[36:], pid)
	uar := mustCommand(t, m, dpa.CreateObject, uarCreate)
	outboxCreate := hwsRequest(uid, dpa.OutboxObject, 0, 80)
	binary.BigEndian.PutUint32(outboxCreate[32:], pid)
	binary.BigEndian.PutUint32(outboxCreate[36:], uar)
	binary.BigEndian.PutUint32(outboxCreate[40:], 7)

	oid := mustCommand(t, m, dpa.CreateObject, outboxCreate)
	resource := m.dpaOutboxes[oid]
	if !resource.pccEnabled || resource.pcc != nil {
		t.Fatal("PCC request lost or activated prematurely")
	}
	backend := &dpaSendOutbox{model: m, owner: uid, process: m.dpaProcessIDs[pid], configuration: oid, uar: uar}
	if err := backend.ApplyCongestionUpdate(dpa.CongestionUpdate{Token: 1, ReciprocalRate: 4096}); err != dpa.ErrPermission {
		t.Fatal("unbound PCC outbox accepted rate update", err)
	}
	other := steeringUID(t, m)
	ownerStatus(t, m, dpa.DestroyObject, hwsRequest(other, dpa.OutboxObject, oid, 16), 16, 5)
	ownerStatus(t, m, dpa.DestroyObject, hwsRequest(uid, dpa.UARObject, uar, 16), 16, 6)
	ownerStatus(t, m, dpa.DestroyObject, hwsRequest(uid, dpa.ProcessObject, pid, 16), 16, 6)
	modify := hwsRequest(uid, dpa.ProcessObject, pid, 272)
	binary.BigEndian.PutUint64(modify[16:], 8)
	binary.BigEndian.PutUint32(modify[104:], oid)
	ownerStatus(t, m, 0xa01, modify, 16, 0)
	modify[108] = 1
	ownerStatus(t, m, 0xa01, modify, 16, 3)
	modify[108] = 0
	ownerStatus(t, m, dpa.DestroyObject, hwsRequest(uid, dpa.OutboxObject, oid, 16), 16, 0)
	ownerStatus(t, m, 0xa01, modify, 16, 5)
	ownerStatus(t, m, dpa.DestroyObject, hwsRequest(uid, dpa.UARObject, uar, 16), 16, 0)
	ownerStatus(t, m, dpa.DestroyObject, hwsRequest(uid, dpa.ProcessObject, pid, 16), 16, 0)
	if len(m.dpaUARs) != 0 || len(m.dpaOutboxes) != 0 {
		t.Fatal("resources leaked")
	}
}
