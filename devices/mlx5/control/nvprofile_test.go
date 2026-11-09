// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package control

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestFlavorNVProfilesRoundTripAndRejectUnavailableModes(t *testing.T) {
	store, _ := openTestStore(t, ZeroTrust)
	for _, kind := range []uint32{NVInternalCPUCap, NVPowerCap, NVPower, NVLinkPort1, NVLinkPort2, NVPFPCI, NVPFPCI | 1<<10} {
		factory, status, err := store.NVConfig(t.Context(), DPU, kind, false, true, make([]byte, 256))
		if err != nil || status != 0 {
			t.Fatalf("read %x: %d %v", kind, status, err)
		}
		_, status, err = store.NVConfig(t.Context(), DPU, kind, true, false, factory)
		expected := byte(0)
		if NVSupport(kind)&2 == 0 {
			expected = NVWriteDenied
		}
		if err != nil || status != expected {
			t.Fatalf("write %x: %d %v", kind, status, err)
		}
		next, status, err := store.NVConfig(t.Context(), DPU, kind, false, false, make([]byte, 256))
		if err != nil || status != 0 || !bytes.Equal(next, factory) {
			t.Fatalf("roundtrip %x: %x %d %v", kind, next, status, err)
		}
	}
	for _, kind := range []uint32{NVPower, NVLinkPort1, NVPFPCI} {
		data := nvProfile(kind)
		binary.BigEndian.PutUint32(data, ^uint32(0))
		if _, status, err := store.NVConfig(t.Context(), DPU, kind, true, false, data); err != nil || status != 7 {
			t.Fatalf("unmodeled value %x: %d %v", kind, status, err)
		}
	}
	if NVSupport(NVLinkPort2+1<<16) != 0 || NVSupport(NVPFPCI+2<<10) != 0 {
		t.Fatal("advertised absent port/function")
	}
}

func TestFlavorGlobalPCIRequest(t *testing.T) {
	store, _ := openTestStore(t, ZeroTrust)
	data := make([]byte, 12)
	binary.BigEndian.PutUint32(data, 1<<31|1<<28|1<<20|1<<19)
	binary.BigEndian.PutUint32(data[4:], 1<<31|1<<28|1<<16|16)
	if _, status, err := store.NVConfig(t.Context(), DPU, NVGlobalPCI, true, false, data); err != nil || status != 0 {
		t.Fatalf("flavor PCI write: %d %v", status, err)
	}
	config, err := store.Configuration(t.Context())
	if err != nil || !config.Saved.SRIOV || config.Saved.VFs != 16 {
		t.Fatalf("saved VF allocation: %+v %v", config, err)
	}
}

func TestFlavorPFPCIReservesFewerSFs(t *testing.T) {
	store, _ := openTestStore(t, ZeroTrust)
	for total, want := range map[uint32]byte{30: 0, 63: 0, 64: 7} {
		data := nvProfile(NVPFPCI)
		binary.BigEndian.PutUint32(data, 10<<24|1<<23|total)
		if _, status, err := store.NVConfig(t.Context(), DPU, NVPFPCI, true, false, data); err != nil || status != want {
			t.Fatalf("PF_TOTAL_SF=%d: status %d %v, want %d", total, status, err, want)
		}
	}
}

// mlxconfig q reads every expansion-ROM TLV in its database without checking
// MNVQC, so each must answer NEXT and FACTORY reads.
func TestExpansionROMTLVsAnswerFactoryDefaults(t *testing.T) {
	store, _ := openTestStore(t, ZeroTrust)
	want := map[uint32][]byte{
		NVROMCap:            {0xbc, 0, 0, 0},
		NVROMBootConf1:      {0xa0, 0x01, 0, 0x01},
		NVROMBootConf2:      {0, 0, 0, 0},
		NVROMUEFIConf:       {0x80, 0, 0, 0},
		NVROMDebugLevel:     make([]byte, 12),
		NVROMUEFIDebugLevel: {0, 0, 0, 0},
		NVROMIBBootConf:     {0, 0, 0, 0},
	}
	for kind, data := range want {
		kinds := []uint32{kind}
		if kind != NVROMCap {
			kinds = append(kinds, kind|nvPF1)
		}
		for _, kind := range kinds {
			for _, role := range []Role{Host, DPU} {
				for _, factory := range []bool{false, true} {
					out, status, err := store.NVConfig(t.Context(), role, kind, false, factory, make([]byte, 256))
					if err != nil || status != 0 || !bytes.Equal(out, data) {
						t.Fatalf("read %#x factory=%v: %x %d %v", kind, factory, out, status, err)
					}
				}
			}
		}
	}
	// Only host 0's two PFs exist.
	for _, kind := range []uint32{NVROMBootConf1 | 2<<10, NVROMBootConf1 | 1<<18, NVROMCap | nvPF1} {
		if NVSupport(kind) != 0 || NVVersion(kind) != 0 || nvProfile(kind) != nil {
			t.Fatalf("advertised absent function %#x", kind)
		}
	}
}

// MNVQC must report the mlxconfig_host.db version of each expansion-ROM TLV.
// mlxconfig takes that version only from MNVQC and hides newer parameters,
// so version 0 would hide BOOT_RETRY_CNT (nv_rom_boot_conf1 version 1).
func TestExpansionROMTLVsReportDatabaseVersions(t *testing.T) {
	for kind, want := range map[uint32][2]uint32{
		NVROMCap:            {1, 0},
		NVROMBootConf1:      {3, 1},
		NVROMBootConf2:      {3, 2},
		NVROMUEFIConf:       {3, 0},
		NVROMDebugLevel:     {3, 0},
		NVROMUEFIDebugLevel: {3, 0},
		NVROMIBBootConf:     {3, 0},
	} {
		kinds := []uint32{kind}
		if kind != NVROMCap {
			kinds = append(kinds, kind|nvPF1)
		}
		for _, kind := range kinds {
			if got := [2]uint32{NVSupport(kind), NVVersion(kind)}; got != want {
				t.Fatalf("MNVQC %#x: support, version = %v, want %v", kind, got, want)
			}
		}
	}
	for _, kind := range []uint32{NVPFPCI, NVPFPCI | nvPF1, NVGlobalPCI, NVInternalCPU, NVHostPrivilege} {
		if NVVersion(kind) != 0 {
			t.Fatalf("version of %#x: %d", kind, NVVersion(kind))
		}
	}
}

// mlxconfig set treats expansion-ROM TLVs as writable. Per-PF ROM records
// persist as next-boot values like other NV TLVs; nv_rom_cap stays
// read-only, and a zero-trust host still cannot write.
func TestExpansionROMTLVsPersistWrites(t *testing.T) {
	store, path := openTestStore(t, ZeroTrust)
	kind := NVROMBootConf1 | nvPF1
	retries := []byte{0xa3, 0x01, 0, 0x01} // BOOT_RETRY_CNT=3
	if _, status, err := store.NVConfig(t.Context(), Host, kind, true, false, retries); err != nil || status != NVWriteDenied {
		t.Fatalf("zero-trust host write: %d %v", status, err)
	}
	for _, tc := range []struct {
		kind uint32
		data []byte
		want byte
	}{
		{NVROMCap, []byte{0xbc, 0, 0, 0}, NVWriteDenied},
		{kind, retries[:3], 7},
		{kind, append(bytes.Clone(retries), 0, 0, 0, 0), 7},
		{NVROMDebugLevel, []byte{0, 0, 0, 1, 0, 0, 0, 3, 0, 0, 0, 0}, 0},
		{kind, retries, 0},
	} {
		if _, status, err := store.NVConfig(t.Context(), DPU, tc.kind, true, false, tc.data); err != nil || status != tc.want {
			t.Fatalf("write %#x %x: %d %v, want %d", tc.kind, tc.data, status, err, tc.want)
		}
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := reopened.Close(); err != nil {
			t.Error(err)
		}
	})
	for _, tc := range []struct {
		kind    uint32
		factory bool
		want    []byte
	}{
		{kind, false, retries},
		{kind, true, nvProfile(kind)},
		{NVROMBootConf1, false, nvProfile(NVROMBootConf1)}, // PF0 is separate.
		{NVROMDebugLevel, false, []byte{0, 0, 0, 1, 0, 0, 0, 3, 0, 0, 0, 0}},
	} {
		out, status, err := reopened.NVConfig(t.Context(), Host, tc.kind, false, tc.factory, make([]byte, 256))
		if err != nil || status != 0 || !bytes.Equal(out, tc.want) {
			t.Fatalf("read %#x factory=%v: %x %d %v", tc.kind, tc.factory, out, status, err)
		}
	}
	if status, err := reopened.ResetNVConfig(t.Context(), DPU); err != nil || status != 0 {
		t.Fatalf("reset: %d %v", status, err)
	}
	out, status, err := reopened.NVConfig(t.Context(), DPU, kind, false, false, make([]byte, 256))
	if err != nil || status != 0 || !bytes.Equal(out, nvProfile(kind)) {
		t.Fatalf("next-boot after reset: %x %d %v", out, status, err)
	}
}

// mlxconfig set --with_default invalidates (MNVDI) each TLV whose requested
// values are all defaults: next-boot reads return the default again.
func TestInvalidateNVConfigRestoresDefault(t *testing.T) {
	store, _ := openTestStore(t, ZeroTrust)
	data := nvProfile(NVPFPCI)
	binary.BigEndian.PutUint32(data, 10<<24|1<<23|30)
	if _, status, err := store.NVConfig(t.Context(), DPU, NVPFPCI, true, false, data); err != nil || status != 0 {
		t.Fatalf("write PF_TOTAL_SF=30: %d %v", status, err)
	}
	cpu := make([]byte, 16)
	if _, status, err := store.NVConfig(t.Context(), DPU, NVInternalCPU, true, false, cpu); err != nil || status != 0 {
		t.Fatalf("write CPU model: %d %v", status, err)
	}
	rom := []byte{0xa3, 0x01, 0, 0x01}
	if _, status, err := store.NVConfig(t.Context(), DPU, NVROMBootConf1|nvPF1, true, false, rom); err != nil || status != 0 {
		t.Fatalf("write BOOT_RETRY_CNT=3: %d %v", status, err)
	}
	for kind, want := range map[uint32]byte{
		NVPFPCI:                0,
		NVPFPCI | nvPF1:        0, // nothing saved: still success
		NVInternalCPU:          0,
		NVROMBootConf1 | nvPF1: 0,
		NVROMBootConf1:         0, // nothing saved: still success
		NVROMCap:               NVWriteDenied,
		NVBaseMACGUID:          NVWriteDenied,
		NVGlobalPCICap:         NVWriteDenied,
		NVHostPrivilege:        NVWriteDenied,
		0x03000197:             4,
		NVLinkPort2 + 1<<16:    4,
	} {
		if status, err := store.InvalidateNVConfig(t.Context(), DPU, kind); err != nil || status != want {
			t.Fatalf("invalidate %#x: %d %v, want %d", kind, status, err, want)
		}
	}
	for kind, want := range map[uint32][]byte{
		NVPFPCI:                nvProfile(NVPFPCI),
		NVInternalCPU:          {0, 0, 0, 1},
		NVROMBootConf1 | nvPF1: nvProfile(NVROMBootConf1),
	} {
		out, status, err := store.NVConfig(t.Context(), DPU, kind, false, false, make([]byte, 256))
		if err != nil || status != 0 || !bytes.Equal(out[:len(want)], want) {
			t.Fatalf("next-boot %#x after invalidate: %x %d %v", kind, out, status, err)
		}
	}
	if len(store.state.NV) != 0 {
		t.Fatalf("saved NV after invalidating every write: %x", store.state.NV)
	}
	// A zero-trust host may not change NV configuration; the embedded CPU
	// setting belongs to the DPU.
	for _, kind := range []uint32{NVPFPCI, NVInternalCPU, NVROMBootConf1} {
		if status, err := store.InvalidateNVConfig(t.Context(), Host, kind); err != nil || status != NVWriteDenied {
			t.Fatalf("host invalidate %#x: %d %v", kind, status, err)
		}
	}
}

// A trusted host may invalidate the TLVs it may write, but still not the
// DPU's embedded-CPU setting.
func TestInvalidateNVConfigByTrustedHost(t *testing.T) {
	store, _ := openTestStore(t, TrustedHost)
	data := nvProfile(NVPFPCI | nvPF1)
	binary.BigEndian.PutUint32(data, 10<<24|1<<23|30)
	if _, status, err := store.NVConfig(t.Context(), Host, NVPFPCI|nvPF1, true, false, data); err != nil || status != 0 {
		t.Fatalf("host write PF_TOTAL_SF=30: %d %v", status, err)
	}
	generation := store.state.Generation
	if status, err := store.InvalidateNVConfig(t.Context(), Host, NVPFPCI|nvPF1); err != nil || status != 0 {
		t.Fatalf("host invalidate: %d %v", status, err)
	}
	if _, exists := store.state.NV[NVPFPCI|nvPF1]; exists || store.state.Generation != generation+1 {
		t.Fatalf("invalidate did not commit: %x generation %d", store.state.NV, store.state.Generation)
	}
	out, status, err := store.NVConfig(t.Context(), Host, NVPFPCI|nvPF1, false, false, make([]byte, 256))
	if err != nil || status != 0 || !bytes.Equal(out, nvProfile(NVPFPCI)) {
		t.Fatalf("next-boot after host invalidate: %x %d %v", out, status, err)
	}
	if status, err := store.InvalidateNVConfig(t.Context(), Host, NVInternalCPU); err != nil || status != NVWriteDenied {
		t.Fatalf("host invalidate CPU model: %d %v", status, err)
	}
}
