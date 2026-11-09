// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package management

import (
	"encoding/binary"
	"testing"

	"github.com/nvidia-dev/vmctl/devices/mlx5/control"
)

// mlxfwreset query and status read MFRL before reporting a reset method;
// an unsupported register makes them fail ("Failed to send Register MFRL").
//
// The replies are pinned. mlxfwreset status (mstflint 4.36 through 4.38)
// derives DPF's reboot method from them:
//
//   - 0x00000140, no pending PCI layout change: warm reboot (level 4), full
//     chip (type 0). A pending change gives command_required
//     "mlxfwreset -d <dev> reset --level 4 --type 0".
//   - 0x80000140, a PCI layout change pending: pci_rescan_required also
//     set. command_required is "Reboot external host is required", which
//     DPF maps to SystemLevelReset.
func TestMFRLReportsWarmRebootOnly(t *testing.T) {
	for _, tc := range []struct {
		rescan bool
		want   uint32
	}{
		{false, 0x00000140},
		{true, 0x80000140},
	} {
		data := make([]byte, 8)
		// A GET buffer may carry stale request bits; the reply replaces them.
		binary.BigEndian.PutUint32(data, 0xffffffff)
		binary.BigEndian.PutUint32(data[4:], 0xffffffff)
		if status := mfrl(false, tc.rescan, data); status != 0 {
			t.Fatalf("rescan %v: MFRL GET status=%d", tc.rescan, status)
		}
		if binary.BigEndian.Uint32(data) != 0 {
			t.Fatalf("rescan %v: reserved dword %x", tc.rescan, data[:4])
		}
		word := binary.BigEndian.Uint32(data[4:])
		if word != tc.want {
			t.Fatalf("rescan %v: MFRL %#08x, want %#08x", tc.rescan, word, tc.want)
		}
		if level := word & 0xff; level != 1<<6 {
			t.Fatalf("rescan %v: reset_level %#x, want warm reboot (bit 6) only", tc.rescan, level)
		}
		if typ := word >> 8 & 0xff; typ != 1 {
			t.Fatalf("rescan %v: reset_type %#x, want full chip only", tc.rescan, typ)
		}
		if state := word >> 16 & 0xf; state != 0 {
			t.Fatalf("rescan %v: reset_state %d, want idle", tc.rescan, state)
		}
		if word>>21&0x3ff != 0 {
			t.Fatalf("rescan %v: PCI reset fields set: %#08x", tc.rescan, word)
		}
		if rescan := word>>31 != 0; rescan != tc.rescan {
			t.Fatalf("rescan %v: pci_rescan_required %v", tc.rescan, rescan)
		}
	}
}

func TestMFRLSetAcceptsOnlyTheAdvertisedReset(t *testing.T) {
	set := func(word uint32) byte {
		t.Helper()
		data := make([]byte, 8)
		binary.BigEndian.PutUint32(data[4:], word)
		status, err := access(t.Context(), nil, control.DPU, 0x9028, true, data)
		if err != nil {
			t.Fatal(err)
		}
		return status
	}
	if status := set(1 << 6); status != 0 {
		t.Fatalf("warm reboot SET status=%d", status)
	}
	// mlxconfig set arms PERST together with the PCIe link trigger (0x48).
	if status := set(1<<6 | 1<<3); status != 0 {
		t.Fatalf("mlxconfig reset preparation SET status=%d", status)
	}
	// Read-only reset_type and reset_state bits echoed back from a GET are ignored.
	if status := set(1<<8 | 1<<6); status != 0 {
		t.Fatalf("warm reboot SET with echoed reset_type status=%d", status)
	}
	// So is a read-only pci_rescan_required echoed back from a GET.
	if status := set(1<<31 | 1<<8 | 1<<6); status != 0 {
		t.Fatalf("warm reboot SET with echoed pci_rescan_required status=%d", status)
	}
	for _, tc := range []struct {
		name string
		word uint32
	}{
		{"no level", 0},
		{"live patch", 1 << 0},
		{"pci reset", 1 << 3},
		{"warm reboot and live patch", 1<<6 | 1<<0},
		{"immediate reset", 1<<6 | 1<<1},
		{"arm only type", 1<<6 | 3<<24},
		{"pci sync start driver flow", 1<<6 | 1<<29},
		{"pci sync start tool flow", 1<<6 | 1<<30},
		{"pci sync resp", 1<<6 | 1<<27},
		{"pci reset method", 1<<6 | 1<<21},
	} {
		if status := set(tc.word); status != 7 {
			t.Errorf("%s: SET status=%d, want 7 (bad parameter)", tc.name, status)
		}
	}
	data := make([]byte, 8)
	binary.BigEndian.PutUint32(data, 1)
	binary.BigEndian.PutUint32(data[4:], 1<<6)
	if status, _ := access(t.Context(), nil, control.DPU, 0x9028, true, data); status != 7 {
		t.Fatalf("reserved dword SET status=%d", status)
	}
	for _, size := range []int{4, 12} {
		if status, _ := access(t.Context(), nil, control.DPU, 0x9028, false, make([]byte, size)); status != 7 {
			t.Fatalf("%d-byte MFRL status=%d", size, status)
		}
	}
}

func TestMFRLIsAdvertisedAndRoutedToTheAuthority(t *testing.T) {
	if !Supported(0x9028) {
		t.Fatal("MFRL not routed to the authority")
	}
	caps := make([]byte, 72)
	if status, err := access(t.Context(), nil, control.DPU, 0x907f, false, caps); err != nil || status != 0 {
		t.Fatalf("MCAM status=%d error=%v", status, err)
	}
	// mng_access_reg_cap_mask bit n is register 0x9000+n; bits 63..32 are at byte 16.
	if binary.BigEndian.Uint32(caps[16:])&(1<<8) == 0 {
		t.Fatalf("MCAM does not advertise MFRL: %x", caps[16:20])
	}
	// mng_feature_cap_mask bit 45, MFRL.pci_rescan_required; bits 63..32
	// are at byte 48, where mlxfwreset reads them.
	if binary.BigEndian.Uint32(caps[48:]) != 1<<13 {
		t.Fatalf("MCAM features: %x, want only pci_rescan_required", caps[40:56])
	}
}
