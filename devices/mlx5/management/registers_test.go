// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package management

import (
	"encoding/binary"
	"github.com/nvidia-dev/vmctl/devices/mlx5/control"
	"github.com/nvidia-dev/vmctl/devices/mlx5/internal/testfs"
	"testing"
)

// MFT uses MGIR, not HCA num_ports, to enumerate LINK_TYPE_P1/P2.
func TestMGIRAdvertisesBothPhysicalPorts(t *testing.T) {
	path := testfs.New(t)
	if err := control.Initialize(t.Context(), path, control.ZeroTrust); err != nil {
		t.Fatal(err)
	}
	store, err := control.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Error(err)
		}
	})
	data := make([]byte, 160)
	status, err := access(t.Context(), store, control.DPU, 0x9020, false, data)
	if err != nil {
		t.Fatal(err)
	}
	if status != 0 || (binary.BigEndian.Uint32(data[4:])>>16)&0xfff != 2 {
		t.Fatalf("MGIR status=%d hardware=%x", status, data[:16])
	}
}

func TestManagementRegistersShareFactoryMAC(t *testing.T) {
	path := testfs.New(t)
	if err := control.Initialize(t.Context(), path, control.ZeroTrust); err != nil {
		t.Fatal(err)
	}
	store, err := control.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Error(err)
		}
	})
	configuration, err := store.Configuration(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	mac := configuration.MAC(0)
	for _, role := range []control.Role{control.Host, control.DPU} {
		mgir := make([]byte, 160)
		status, err := access(t.Context(), store, role, 0x9020, false, mgir)
		if err != nil {
			t.Fatal(err)
		}
		if status != 0 || string(mgir[18:24]) != string(mac[:]) {
			t.Fatalf("MGIR: status %d MAC %x, want %x", status, mgir[18:24], mac)
		}
		for _, mode := range []uint32{0, 2} {
			nv := make([]byte, 76)
			binary.BigEndian.PutUint32(nv, 64|mode<<22)
			binary.BigEndian.PutUint32(nv[4:], control.NVBaseMACGUID)
			status, err := access(t.Context(), store, role, 0x9024, false, nv)
			if err != nil {
				t.Fatal(err)
			}
			if status != 0 || binary.BigEndian.Uint32(nv)&0x1ff != 16 || string(nv[14:20]) != string(mac[:]) {
				t.Fatalf("MNVDA: status %d payload %x", status, nv)
			}
		}
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := access(t.Context(), store, control.DPU, 0x9020, false, make([]byte, 160)); err == nil {
		t.Fatal("unavailable identity store returned a successful MGIR response")
	}
}

// The exact MNVQC and MNVDA (NEXT and DEFAULT) reads the stock BFB's
// mlxconfig q sends over the ICMD gateway for the expansion-ROM TLVs.
func TestMlxconfigQueryReadsExpansionROMTLVs(t *testing.T) {
	path := testfs.New(t)
	if err := control.Initialize(t.Context(), path, control.ZeroTrust); err != nil {
		t.Fatal(err)
	}
	store, err := control.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Error(err)
		}
	})
	for kind, length := range map[uint32]uint32{
		control.NVROMCap: 4, control.NVROMBootConf2: 4, control.NVROMUEFIConf: 4, control.NVROMDebugLevel: 12,
		control.NVROMUEFIDebugLevel: 4, control.NVROMBootConf1: 4, control.NVROMIBBootConf: 4,
	} {
		qc := make([]byte, 8)
		binary.BigEndian.PutUint32(qc, kind)
		if status, err := access(t.Context(), store, control.DPU, 0x9030, false, qc); err != nil || status != 0 ||
			binary.BigEndian.Uint32(qc[4:]) != 1 {
			t.Fatalf("MNVQC %#x: %x %d %v", kind, qc, status, err)
		}
		for _, header := range []uint32{0x02090100, 0x02890100} {
			nv := make([]byte, 12+256)
			binary.BigEndian.PutUint32(nv, header)
			binary.BigEndian.PutUint32(nv[4:], kind)
			status, err := access(t.Context(), store, control.DPU, 0x9024, false, nv)
			if err != nil || status != 0 || binary.BigEndian.Uint32(nv) != header&^0x1ff|length {
				t.Fatalf("MNVDA %#x header %#x: %x %d %v", kind, header, nv[:16], status, err)
			}
		}
	}
	nv := make([]byte, 12+256)
	binary.BigEndian.PutUint32(nv, 0x02090100)
	binary.BigEndian.PutUint32(nv[4:], control.NVROMBootConf1)
	if status, err := access(t.Context(), store, control.DPU, 0x9024, false, nv); err != nil || status != 0 ||
		binary.BigEndian.Uint32(nv[12:]) != 0xa0010001 {
		t.Fatalf("nv_rom_boot_conf1: %x %d %v", nv[12:16], status, err)
	}
}

// MNVDI as mlxconfig set --with_default sends it: a SET of the 12-byte NV
// header (length 0, over_en, mlxconfig writer) and the TLV type.
func TestMNVDIInvalidatesOneTLV(t *testing.T) {
	path := testfs.New(t)
	if err := control.Initialize(t.Context(), path, control.ZeroTrust); err != nil {
		t.Fatal(err)
	}
	store, err := control.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Error(err)
		}
	})
	nv := make([]byte, 12+16)
	binary.BigEndian.PutUint32(nv, 16)
	binary.BigEndian.PutUint32(nv[4:], control.NVInternalCPU)
	if status, err := access(t.Context(), store, control.DPU, 0x9024, true, nv); err != nil || status != 0 {
		t.Fatalf("MNVDA write: %d %v", status, err)
	}
	mnvdi := func(header, kind uint32) []byte {
		b := make([]byte, 12)
		binary.BigEndian.PutUint32(b, header)
		binary.BigEndian.PutUint32(b[4:], kind)
		return b
	}
	const header = 1<<25 | 0x3<<16 // over_en, an ICMD writer id
	for _, tc := range []struct {
		write bool
		data  []byte
		want  byte
	}{
		{false, mnvdi(header, control.NVInternalCPU), 6},
		{true, mnvdi(header|4, control.NVInternalCPU), 7},
		{true, mnvdi(header|1<<23, control.NVInternalCPU), 7},
		{true, append(mnvdi(header, control.NVInternalCPU), 0, 0, 0, 0), 7},
		{true, mnvdi(header, control.NVROMBootConf1), control.NVWriteDenied},
		{true, mnvdi(header, control.NVInternalCPU), 0},
	} {
		if status, err := access(t.Context(), store, control.DPU, 0x9025, tc.write, tc.data); err != nil || status != tc.want {
			t.Fatalf("MNVDI write=%v %x: %d %v, want %d", tc.write, tc.data, status, err, tc.want)
		}
	}
	nv = make([]byte, 12+256)
	binary.BigEndian.PutUint32(nv, 0x02090100)
	binary.BigEndian.PutUint32(nv[4:], control.NVInternalCPU)
	if status, err := access(t.Context(), store, control.DPU, 0x9024, false, nv); err != nil || status != 0 ||
		binary.BigEndian.Uint32(nv[12:]) != 1 {
		t.Fatalf("next-boot CPU model after MNVDI: %x %d %v", nv[12:16], status, err)
	}
	if !Supported(0x9025) {
		t.Fatal("MNVDI not served over ACCESS_REG")
	}
}
