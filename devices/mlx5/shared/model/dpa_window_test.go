// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"testing"
)

func TestDPAWindowMailboxAndHostTransfer(t *testing.T) {
	m, mem, uid, _, _, key, _, mid := counterASOFixture(t)
	raw := mailboxDPAImage()
	if err := mem.Write(0x60000, raw); err != nil {
		t.Fatal(err)
	}
	process := hwsRequest(uid, dpa.ProcessObject, 0, 272)
	binary.BigEndian.PutUint32(process[32:], key)
	binary.BigEndian.PutUint32(process[36:], uint32(len(raw)))
	binary.BigEndian.PutUint64(process[40:], 0x100000000)
	pid := mustCommand(t, m, dpa.CreateObject, process)
	// A window alone pins its PD even without any MRs or queue dependencies.
	isolatedPD := mustCommand(t, m, 0x800, steeringRequest(uid, 16))
	isolated := hwsRequest(uid, dpa.WindowObject, 0, 80)
	binary.BigEndian.PutUint32(isolated[32:], isolatedPD)
	binary.BigEndian.PutUint32(isolated[36:], pid)
	isolatedWindow := mustCommand(t, m, dpa.CreateObject, isolated)
	pdDestroy := counterPDRequest(uid, isolatedPD, 0)
	ownerStatus(t, m, 0x801, pdDestroy, 16, 6)
	ownerStatus(t, m, dpa.DestroyObject, hwsRequest(uid, dpa.WindowObject, isolatedWindow, 16), 16, 0)
	ownerStatus(t, m, 0x801, pdDestroy, 16, 0)
	pd := get32(m.mkeys[key>>8], "mkc", "pd")
	create := hwsRequest(uid, dpa.WindowObject, 0, 80)
	binary.BigEndian.PutUint32(create[32:], pd)
	binary.BigEndian.PutUint32(create[36:], pid)
	other := steeringUID(t, m)
	wrong := append([]byte(nil), create...)
	binary.BigEndian.PutUint16(wrong[2:], other)
	ownerStatus(t, m, dpa.CreateObject, wrong, 16, 5)
	object := mustCommand(t, m, dpa.CreateObject, create)
	modify := hwsRequest(uid, dpa.ProcessObject, pid, 272)
	binary.BigEndian.PutUint64(modify[16:], 2)
	binary.BigEndian.PutUint32(modify[72:], object)
	ownerStatus(t, m, 0xa01, modify, 16, 0)
	modify[75]++
	ownerStatus(t, m, 0xa01, modify, 16, 5)
	modify[75]--
	modify[80] = 1
	ownerStatus(t, m, 0xa01, modify, 16, 3)
	modify[80] = 0
	binary.BigEndian.PutUint64(modify[16:], 16)
	ownerStatus(t, m, 0xa01, modify, 16, 2)
	ownerStatus(t, m, dpa.DestroyObject, hwsRequest(uid, dpa.ProcessObject, pid, 16), 16, 6)
	backend := &dpaHostWindow{m, uid, pd}
	payload := bytes.Repeat([]byte{0x5a}, 32)
	if err := backend.Write(key, 0x100000ff0, payload); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, 32)
	mem.Read(0x60ff0, got[:16])
	mem.Read(0x64000, got[16:])
	if !bytes.Equal(got, payload) {
		t.Fatal(got)
	}
	// Preflight the whole write: a revoked second page must leave the first intact.
	m.userMemory[mid].Pages[1] &^= 2
	if err := backend.Write(key, 0x100000ff0, bytes.Repeat([]byte{9}, 32)); err != dpa.ErrPermission {
		t.Fatal(err)
	}
	mem.Read(0x60ff0, got[:16])
	if !bytes.Equal(got[:16], payload[:16]) {
		t.Fatal("partial rejected write")
	}
	if err := backend.Read(key, 0x100000ff0, got); err != nil {
		t.Fatal(err)
	}
	if err := (&dpaHostWindow{m, other, pd}).Read(key, 0x100000ff0, got); err != dpa.ErrPermission {
		t.Fatal(err)
	}
	if err := (&dpaHostWindow{m, uid, pd + 1}).Read(key, 0x100000ff0, got); err != dpa.ErrPermission {
		t.Fatal(err)
	}
	ownerStatus(t, m, dpa.DestroyObject, hwsRequest(other, dpa.WindowObject, object, 16), 16, 5)
	ownerStatus(t, m, dpa.DestroyObject, hwsRequest(uid, dpa.WindowObject, object, 16), 16, 0)
	ownerStatus(t, m, dpa.DestroyObject, hwsRequest(uid, dpa.ProcessObject, pid, 16), 16, 0)
	if len(m.dpaWindows) != 0 {
		t.Fatal("window leaked")
	}
}
