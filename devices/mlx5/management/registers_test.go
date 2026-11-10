// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package management

import (
	"bytes"
	"encoding/binary"
	"github.com/NVIDIA/vmctl/devices/mlx5/control"
	"github.com/NVIDIA/vmctl/devices/mlx5/internal/testfs"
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

func openRegisterStore(t *testing.T, mode control.Mode) *control.Store {
	t.Helper()
	path := testfs.New(t)
	if err := control.Initialize(t.Context(), path, mode); err != nil {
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
	return store
}

// The exact MNVQC and MNVDA (NEXT and DEFAULT) reads the stock BFB's
// mlxconfig q sends over the ICMD gateway for the expansion-ROM TLVs. MNVQC
// carries the mlxconfig_host.db TLV version in bits 4..7: mlxconfig hides
// BOOT_RETRY_CNT unless nv_rom_boot_conf1 reports version 1 or later.
func TestMlxconfigQueryReadsExpansionROMTLVs(t *testing.T) {
	store := openRegisterStore(t, control.ZeroTrust)
	for kind, want := range map[uint32][2]uint32{
		control.NVROMCap:            {4, 0x01},
		control.NVROMBootConf2:      {4, 0x23},
		control.NVROMUEFIConf:       {4, 0x03},
		control.NVROMDebugLevel:     {12, 0x03},
		control.NVROMUEFIDebugLevel: {4, 0x03},
		control.NVROMBootConf1:      {4, 0x13},
		control.NVROMIBBootConf:     {4, 0x03},
	} {
		length, mnvqc := want[0], want[1]
		qc := make([]byte, 8)
		binary.BigEndian.PutUint32(qc, kind)
		if status, err := access(t.Context(), store, control.DPU, 0x9030, false, qc); err != nil || status != 0 ||
			binary.BigEndian.Uint32(qc[4:]) != mnvqc {
			t.Fatalf("MNVQC %#x: %x %d %v, want %#x", kind, qc, status, err, mnvqc)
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

// mlxconfig set BOOT_RETRY_CNT=3 writes nv_rom_boot_conf1 with MNVDA. The
// next-boot value changes; the DEFAULT read keeps the factory value.
func TestMlxconfigSetWritesExpansionROMTLV(t *testing.T) {
	store := openRegisterStore(t, control.ZeroTrust)
	kind := control.NVROMBootConf1 | 1<<10 // PF1
	set := make([]byte, 12+4)
	binary.BigEndian.PutUint32(set, 1<<25|9<<16|4) // over_en, mlxconfig writer, length 4
	binary.BigEndian.PutUint32(set[4:], kind)
	binary.BigEndian.PutUint32(set[12:], 0xa3010001)
	if status, err := access(t.Context(), store, control.DPU, 0x9024, true, bytes.Clone(set)); err != nil || status != 0 {
		t.Fatalf("MNVDA SET: %d %v", status, err)
	}
	if status, err := access(t.Context(), store, control.Host, 0x9024, true, bytes.Clone(set)); err != nil ||
		status != control.NVWriteDenied {
		t.Fatalf("zero-trust host MNVDA SET: %d %v", status, err)
	}
	for header, want := range map[uint32]uint32{0x02090100: 0xa3010001, 0x02890100: 0xa0010001} {
		nv := make([]byte, 12+256)
		binary.BigEndian.PutUint32(nv, header)
		binary.BigEndian.PutUint32(nv[4:], kind)
		if status, err := access(t.Context(), store, control.DPU, 0x9024, false, nv); err != nil || status != 0 ||
			binary.BigEndian.Uint32(nv[12:]) != want {
			t.Fatalf("MNVDA header %#x: %x %d %v, want %#x", header, nv[12:16], status, err, want)
		}
	}
	capSet := make([]byte, 12+4)
	binary.BigEndian.PutUint32(capSet, 1<<25|9<<16|4)
	binary.BigEndian.PutUint32(capSet[4:], control.NVROMCap)
	if status, err := access(t.Context(), store, control.DPU, 0x9024, true, capSet); err != nil || status != control.NVWriteDenied {
		t.Fatalf("nv_rom_cap SET: %d %v", status, err)
	}
}

// mnvdi builds MNVDI as mstflint nvdiCom5thGen sends it: the 12-byte NV
// header (length 0, over_en, writer_id WRITER_ID_ICMD_MLXCONFIG) and the TLV
// type. hostIDValid sets writer_host_id (bit 9), as mlxconfig does when the
// TLV's host ID is valid.
func mnvdi(kind uint32, hostIDValid bool) []byte {
	header := uint32(1<<25 | 9<<16)
	if hostIDValid {
		header |= 1 << 9
	}
	b := make([]byte, 12)
	binary.BigEndian.PutUint32(b, header)
	binary.BigEndian.PutUint32(b[4:], kind)
	return b
}

// MNVDI as mlxconfig set --with_default sends it, from the DPU.
func TestMNVDIInvalidatesOneTLV(t *testing.T) {
	store := openRegisterStore(t, control.ZeroTrust)
	if binary.BigEndian.Uint32(mnvdi(0, false)) != 0x02090000 || binary.BigEndian.Uint32(mnvdi(0, true)) != 0x02090200 {
		t.Fatalf("mlxconfig MNVDI header: %x %x", mnvdi(0, false)[:4], mnvdi(0, true)[:4])
	}
	write := func(kind uint32, data []byte) {
		t.Helper()
		nv := make([]byte, 12+len(data))
		binary.BigEndian.PutUint32(nv, uint32(len(data)))
		binary.BigEndian.PutUint32(nv[4:], kind)
		copy(nv[12:], data)
		if status, err := access(t.Context(), store, control.DPU, 0x9024, true, nv); err != nil || status != 0 {
			t.Fatalf("MNVDA write %#x: %d %v", kind, status, err)
		}
	}
	write(control.NVInternalCPU, make([]byte, 16))
	write(control.NVROMBootConf1|1<<10, []byte{0xa3, 0x01, 0, 0x01})
	header := func(data []byte, set uint32) []byte {
		binary.BigEndian.PutUint32(data, binary.BigEndian.Uint32(data)|set)
		return data
	}
	for _, tc := range []struct {
		write bool
		data  []byte
		want  byte
	}{
		{false, mnvdi(control.NVInternalCPU, false), 6},
		{true, header(mnvdi(control.NVInternalCPU, false), 4), 7},     // nonzero length
		{true, header(mnvdi(control.NVInternalCPU, false), 1<<23), 7}, // default_
		{true, header(mnvdi(control.NVInternalCPU, false), 1<<22), 7}, // read_current
		{true, append(mnvdi(control.NVInternalCPU, false), 0, 0, 0, 0), 7},
		{true, mnvdi(control.NVHostPrivilege|1<<18, true), 7}, // another host
		{true, mnvdi(control.NVROMCap, false), control.NVWriteDenied},
		{true, mnvdi(control.NVHostPrivilege, true), control.NVWriteDenied},
		{true, mnvdi(0x03000197, true), 4},
		{true, mnvdi(control.NVInternalCPU, false), 0},
		{true, mnvdi(control.NVROMBootConf1|1<<10, true), 0},
		{true, mnvdi(control.NVROMBootConf1|1<<10, true), 0}, // nothing saved: still success
	} {
		if status, err := access(t.Context(), store, control.DPU, 0x9025, tc.write, tc.data); err != nil || status != tc.want {
			t.Fatalf("MNVDI write=%v %x: %d %v, want %d", tc.write, tc.data, status, err, tc.want)
		}
	}
	for kind, want := range map[uint32]uint32{control.NVInternalCPU: 1, control.NVROMBootConf1 | 1<<10: 0xa0010001} {
		nv := make([]byte, 12+256)
		binary.BigEndian.PutUint32(nv, 0x02090100)
		binary.BigEndian.PutUint32(nv[4:], kind)
		if status, err := access(t.Context(), store, control.DPU, 0x9024, false, nv); err != nil || status != 0 ||
			binary.BigEndian.Uint32(nv[12:]) != want {
			t.Fatalf("next-boot %#x after MNVDI: %x %d %v", kind, nv[12:16], status, err)
		}
	}
	if !Supported(0x9025) {
		t.Fatal("MNVDI not served over ACCESS_REG")
	}
	// A zero-trust host may not invalidate.
	if status, err := access(t.Context(), store, control.Host, 0x9025, true, mnvdi(control.NVPFPCI, true)); err != nil ||
		status != control.NVWriteDenied {
		t.Fatalf("zero-trust host MNVDI: %d %v", status, err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := access(t.Context(), store, control.DPU, 0x9025, true, mnvdi(control.NVInternalCPU, false)); err == nil {
		t.Fatal("unavailable store returned a successful MNVDI response")
	}
}

// A trusted host invalidates its PF's saved value with the header real
// mlxconfig sends, including writer_host_id.
func TestMNVDIByTrustedHost(t *testing.T) {
	store := openRegisterStore(t, control.TrustedHost)
	kind := control.NVPFPCI | 1<<10 // PF1
	// Each header form invalidates a saved value: save PF_TOTAL_SF=30 again
	// before each one, and check that next boot reads the default 63 after.
	for _, hostIDValid := range []bool{true, false} {
		nv := make([]byte, 12+16)
		binary.BigEndian.PutUint32(nv, 1<<25|9<<16|16)
		binary.BigEndian.PutUint32(nv[4:], kind)
		binary.BigEndian.PutUint32(nv[12:], 10<<24|1<<23|30)
		binary.BigEndian.PutUint32(nv[16:], 228)
		if status, err := access(t.Context(), store, control.Host, 0x9024, true, nv); err != nil || status != 0 {
			t.Fatalf("host MNVDA write PF_TOTAL_SF=30: %d %v", status, err)
		}
		if status, err := access(t.Context(), store, control.Host, 0x9025, true, mnvdi(kind, hostIDValid)); err != nil || status != 0 {
			t.Fatalf("host MNVDI writer_host_id=%v: %d %v", hostIDValid, status, err)
		}
		nv = make([]byte, 12+256)
		binary.BigEndian.PutUint32(nv, 0x02090100)
		binary.BigEndian.PutUint32(nv[4:], kind)
		if status, err := access(t.Context(), store, control.Host, 0x9024, false, nv); err != nil || status != 0 ||
			binary.BigEndian.Uint32(nv[12:])&0xffff != 63 {
			t.Fatalf("next-boot PF_TOTAL_SF after host MNVDI writer_host_id=%v: %x %d %v", hostIDValid, nv[12:16], status, err)
		}
	}
	if status, err := access(t.Context(), store, control.Host, 0x9025, true, mnvdi(control.NVInternalCPU, true)); err != nil ||
		status != control.NVWriteDenied {
		t.Fatalf("host MNVDI of CPU model: %d %v", status, err)
	}
}
