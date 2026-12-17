// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/shared/dpa"
	"testing"
)

func TestDPARegisteredImageRead(t *testing.T) {
	m, mem, uid, _, _, key, _, mid := counterASOFixture(t)
	expected := bytes.Repeat([]byte{0xa5}, 64)
	if err := mem.Write(0x60ff0, expected[:16]); err != nil {
		t.Fatal(err)
	}
	if err := mem.Write(0x64000, expected[16:]); err != nil {
		t.Fatal(err)
	}
	wire := steeringRequest(uid, 272)
	binary.BigEndian.PutUint16(wire, dpa.CreateObject)
	binary.BigEndian.PutUint16(wire[6:], dpa.ProcessObject)
	binary.BigEndian.PutUint32(wire[32:], key)
	binary.BigEndian.PutUint32(wire[36:], 64)
	binary.BigEndian.PutUint64(wire[40:], 0x100000ff0)
	request, status := dpa.DecodeRequest(wire, 16)
	if status != 0 {
		t.Fatal(status)
	}
	got, err := m.readDPAImage(uid, request)
	if err != nil || !bytes.Equal(got, expected) {
		t.Fatal(err, got)
	}
	// Read-only pages remain usable for the executable snapshot.
	for i := range m.userMemory[mid].Pages {
		m.userMemory[mid].Pages[i] &^= 2
	}
	if _, err := m.readDPAImage(uid, request); err != nil {
		t.Fatal(err)
	}
	// Losing access to the second page must fail before any image is returned.
	m.userMemory[mid].Pages[1] &^= 1
	if got, err := m.readDPAImage(uid, request); err != dpa.ErrPermission || got != nil {
		t.Fatal(err, got)
	}
}
func TestDPAImageReadOwnershipAndRevocation(t *testing.T) {
	for _, change := range []func(*Model, uint16, uint32, uint32){
		func(m *Model, u uint16, k, mid uint32) { delete(m.userContexts, u) },
		func(m *Model, u uint16, k, mid uint32) { m.registeredKeys[k>>8].owner = u + 1 },
		func(m *Model, u uint16, k, mid uint32) { m.userMemory[mid].owner = u + 1 },
		func(m *Model, u uint16, k, mid uint32) { delete(m.userMemory, mid) },
		func(m *Model, u uint16, k, mid uint32) { delete(m.mkeys, k>>8) },
		func(m *Model, u uint16, k, mid uint32) { set(m.mkeys[k>>8], "mkc", "lr", 0) },
		func(m *Model, u uint16, k, mid uint32) { set(m.mkeys[k>>8], "mkc", "mkey_7_0", 0) },
		func(m *Model, u uint16, k, mid uint32) {
			pd := get32(m.mkeys[k>>8], "mkc", "pd")
			m.resourceOwners[resourceKey{0x800, pd}] = u + 1
		},
	} {
		m, _, uid, _, _, key, _, mid := counterASOFixture(t)
		change(m, uid, key, mid)
		dst := bytes.Repeat([]byte{0x5a}, 64)
		if err := m.readOwnedRegisteredMemory(uid, key, 0x100000000, dst); err != dpa.ErrPermission {
			t.Fatal(err)
		}
		if !bytes.Equal(dst, bytes.Repeat([]byte{0x5a}, 64)) {
			t.Fatal("invalid read modified output")
		}
	}
}
