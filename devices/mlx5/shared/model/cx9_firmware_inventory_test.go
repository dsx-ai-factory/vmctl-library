//go:build connectx9

// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: Apache-2.0
package model

import (
	"encoding/binary"
	sharedfirmware "github.com/nvidia-dev/vmctl/devices/mlx5/shared/firmware"
	"testing"
)

func TestFirmwareInventoryUsesExistingRegisterAuthority(t *testing.T) {
	m, _ := newTestModel(t)
	m.enabled = true
	if err := m.SetFirmware("82.48.1886", "MT_0000001774"); err != nil {
		t.Fatal(err)
	}
	p := make([]byte, 160)
	if st := m.AccessManagementRegister(0x9020, false, p); st != 0 || string(p[48:61]) != "MT_0000001774" || binary.BigEndian.Uint32(p[76:]) != 1886 {
		t.Fatalf("MFT MGIR %d %x", st, p)
	}
	in, out := make([]byte, 176), make([]byte, 176)
	binary.BigEndian.PutUint16(in[6:], 1)
	binary.BigEndian.PutUint16(in[10:], 0x9020)
	if err := m.accessRegister(in, out); err != nil || out[0] != 0 || string(out[64:77]) != "MT_0000001774" {
		t.Fatalf("kernel MGIR differs: %v %x", err, out)
	}
	if st := m.AccessManagementRegister(0x9062, true, make([]byte, 32)); st == 0 {
		t.Fatal("read-only inventory accepted update handle acquisition")
	}
	if st := m.AccessManagementRegister(0x9063, true, make([]byte, 32)); st == 0 {
		t.Fatal("read-only inventory accepted image bytes")
	}
}

func TestFirmwareUpdateAuthorityIsPrimaryManagementOnly(t *testing.T) {
	for _, test := range []struct {
		embedded, managed bool
		plane             uint8
		allowed           bool
	}{{true, true, 0, true}, {true, true, 1, false}, {false, true, 0, false}, {false, false, 0, true}} {
		m, _ := newTestModel(t)
		m.ConfigureFunction(test.embedded, test.managed, 7, nil)
		if err := m.ConfigurePlane(test.plane); err != nil {
			t.Fatal(err)
		}
		controller, err := sharedfirmware.NewController([]uint32{16})
		if err != nil {
			t.Fatal(err)
		}
		err = m.ConfigureFirmwareControl(controller)
		if (err == nil) != test.allowed {
			t.Fatalf("embedded=%v managed=%v plane=%d allowed=%v: %v", test.embedded, test.managed, test.plane, test.allowed, err)
		}
	}
}

func TestFirmwareVerifyRetryAndFailureUseMFTStatusMapping(t *testing.T) {
	m, _ := newTestModel(t)
	m.enabled = true
	c, _ := sharedfirmware.NewController([]uint32{4})
	if err := m.ConfigureFirmwareControl(c); err != nil {
		t.Fatal(err)
	}
	invoke := func(command byte, handle, size uint32) (byte, []byte) {
		p := make([]byte, 32)
		p[3] = command
		binary.BigEndian.PutUint32(p[8:], handle)
		binary.BigEndian.PutUint32(p[16:], size)
		st := m.AccessManagementRegister(0x9062, command != 0, p)
		return st, p
	}
	_, p := invoke(0, 0, 0)
	handle := binary.BigEndian.Uint32(p[8:])
	if st, _ := invoke(1, handle, 0); st != 0 {
		t.Fatal(st)
	}
	if st, _ := invoke(3, handle, 4); st != 0 {
		t.Fatal(st)
	}
	p = make([]byte, 144)
	binary.BigEndian.PutUint32(p, handle)
	binary.BigEndian.PutUint16(p[10:], 4)
	if st := m.AccessManagementRegister(0x9063, true, p); st != 0 {
		t.Fatal(st)
	}
	if st, _ := invoke(4, handle, 0); st != 8 {
		t.Fatalf("MFT requires resource unavailable 8, got %d", st)
	}
	request := <-c.Requests
	c.Replies <- sharedfirmware.Reply{Epoch: request.Epoch, Operation: sharedfirmware.Stage, ErrorCode: 2}
	if st, p := invoke(4, handle, 0); st != 7 || p[14] != 2 {
		t.Fatalf("digest failure lost: status=%d payload=%x", st, p)
	}
}

func TestFirmwareInventoryRejectsShortQueriesWithSelectedMetadata(t *testing.T) {
	m, _ := newTestModel(t)
	m.enabled = true
	if err := m.LoadBurnedFirmware("82.48.1886", "MT_0000001774", 16); err != nil {
		t.Fatal(err)
	}
	for _, id := range []uint16{0x9020, 0x902c, 0x9060, 0x9061, 0x9062, 0x9063, 0x9064, 0x907f} {
		for size := 4; size < 16; size += 4 {
			if st := m.AccessManagementRegister(id, false, make([]byte, size)); st == 0 {
				t.Fatalf("short register %x/%d accepted", id, size)
			}
		}
	}
}
