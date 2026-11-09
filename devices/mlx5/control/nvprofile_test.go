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
// MNVQC, so each must answer NEXT and FACTORY reads; writes stay denied.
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
			kinds = append(kinds, kind|1<<10)
		}
		for _, kind := range kinds {
			if NVSupport(kind) != 1 {
				t.Fatalf("MNVQC %#x: %d", kind, NVSupport(kind))
			}
			for _, role := range []Role{Host, DPU} {
				for _, factory := range []bool{false, true} {
					out, status, err := store.NVConfig(t.Context(), role, kind, false, factory, make([]byte, 256))
					if err != nil || status != 0 || !bytes.Equal(out, data) {
						t.Fatalf("read %#x factory=%v: %x %d %v", kind, factory, out, status, err)
					}
				}
			}
			if _, status, err := store.NVConfig(t.Context(), DPU, kind, true, false, data); err != nil || status != NVWriteDenied {
				t.Fatalf("write %#x: %d %v", kind, status, err)
			}
		}
	}
	// Only host 0's two PFs exist.
	for _, kind := range []uint32{NVROMBootConf1 | 2<<10, NVROMBootConf1 | 1<<18, NVROMCap | 1<<10} {
		if NVSupport(kind) != 0 || nvProfile(kind) != nil {
			t.Fatalf("advertised absent function %#x", kind)
		}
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
	for kind, want := range map[uint32]byte{
		NVPFPCI:             0,
		NVPFPCI | 1<<10:     0, // nothing saved: still success
		NVInternalCPU:       0,
		NVROMBootConf1:      NVWriteDenied,
		NVROMCap:            NVWriteDenied,
		NVBaseMACGUID:       NVWriteDenied,
		NVGlobalPCICap:      NVWriteDenied,
		NVHostPrivilege:     NVWriteDenied,
		0x03000197:          4,
		NVLinkPort2 + 1<<16: 4,
	} {
		if status, err := store.InvalidateNVConfig(t.Context(), DPU, kind); err != nil || status != want {
			t.Fatalf("invalidate %#x: %d %v, want %d", kind, status, err, want)
		}
	}
	for kind, want := range map[uint32][]byte{NVPFPCI: nvProfile(NVPFPCI), NVInternalCPU: {0, 0, 0, 1}} {
		out, status, err := store.NVConfig(t.Context(), DPU, kind, false, false, make([]byte, 256))
		if err != nil || status != 0 || !bytes.Equal(out[:len(want)], want) {
			t.Fatalf("next-boot %#x after invalidate: %x %d %v", kind, out, status, err)
		}
	}
	// A zero-trust host may not change NV configuration; the embedded CPU
	// setting belongs to the DPU.
	for _, kind := range []uint32{NVPFPCI, NVInternalCPU} {
		if status, err := store.InvalidateNVConfig(t.Context(), Host, kind); err != nil || status != NVWriteDenied {
			t.Fatalf("host invalidate %#x: %d %v", kind, status, err)
		}
	}
}
