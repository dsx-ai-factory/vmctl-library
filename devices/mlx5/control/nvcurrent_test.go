// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package control

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// mlxfwreset status lists a TLV as pending when its CURRENT and NEXT values
// differ. A saved write is pending until the firmware next starts; settings
// nobody changed never are.
func TestNVCurrentConfigTracksTheAppliedConfiguration(t *testing.T) {
	store, path := openTestStore(t, ZeroTrust)
	read := func(s *Store, current bool) []byte {
		t.Helper()
		return readNV(t, s, NVPFPCI, 16, current)
	}
	// State written before the current configuration existed: no change is pending.
	if !bytes.Equal(read(store, true), read(store, false)) {
		t.Fatal("unchanged TLV reads differently as current and next")
	}
	if err := store.ApplyNVConfig(t.Context()); err != nil {
		t.Fatal(err)
	}
	factory := read(store, true)
	fewerSFs := bytes.Clone(factory)
	binary.BigEndian.PutUint32(fewerSFs, binary.BigEndian.Uint32(fewerSFs)&^0xffff|30) // PF_TOTAL_SF 63 -> 30
	if _, status, err := store.NVConfig(t.Context(), DPU, NVPFPCI, true, false, fewerSFs); err != nil || status != 0 {
		t.Fatalf("write: status=%d, %v", status, err)
	}
	if got := read(store, false); !bytes.Equal(got, fewerSFs) {
		t.Fatalf("next boot %x, want %x", got, fewerSFs)
	}
	if got := read(store, true); !bytes.Equal(got, factory) {
		t.Fatalf("current %x before the firmware restarts, want %x", got, factory)
	}
	// An untouched TLV is not pending.
	cur, next := readNV(t, store, NVLinkPort1, 4, true), readNV(t, store, NVLinkPort1, 4, false)
	if !bytes.Equal(cur, next) {
		t.Fatalf("untouched TLV current %x next %x", cur, next)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	// The firmware restarts: the saved value applies, and it survives reopening.
	restarted, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	if got := read(restarted, true); !bytes.Equal(got, factory) {
		t.Fatalf("current %x after reopening without a firmware start", got)
	}
	if err := restarted.ApplyNVConfig(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := read(restarted, true); !bytes.Equal(got, fewerSFs) {
		t.Fatalf("current %x after the firmware start, want %x", got, fewerSFs)
	}
	if err := restarted.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if got := read(reopened, true); !bytes.Equal(got, fewerSFs) {
		t.Fatalf("applied configuration not persisted: %x", got)
	}
}

// readNV reads a TLV's CURRENT or NEXT value as the DPU and fails the test on
// any error or nonzero status.
func readNV(t *testing.T, s *Store, kind uint32, size int, current bool) []byte {
	t.Helper()
	var out []byte
	var status byte
	var err error
	if current {
		out, status, err = s.NVCurrentConfig(t.Context(), DPU, kind, make([]byte, size))
	} else {
		out, status, err = s.NVConfig(t.Context(), DPU, kind, false, false, make([]byte, size))
	}
	if err != nil || status != 0 {
		t.Fatalf("read %#08x current=%v: status=%d, %v", kind, current, status, err)
	}
	return out
}

// SR-IOV and the VF count take effect at the host reset that activates them,
// not at a firmware start, so CURRENT global PCI reports the active settings
// and a saved VF change stays pending until that reset.
func TestNVCurrentGlobalPCIFollowsTheActiveSettings(t *testing.T) {
	store, path := openTestStore(t, ZeroTrust)
	if err := store.ApplyNVConfig(t.Context()); err != nil {
		t.Fatal(err)
	}
	factory := readNV(t, store, NVGlobalPCI, 12, true)
	vfs := bytes.Clone(factory)
	binary.BigEndian.PutUint32(vfs[4:], 0x80000010) // NUM_OF_VFS=16
	if _, status, err := store.NVConfig(t.Context(), DPU, NVGlobalPCI, true, false, vfs); err != nil || status != 0 {
		t.Fatalf("write: status=%d, %v", status, err)
	}
	if got := readNV(t, store, NVGlobalPCI, 12, true); !bytes.Equal(got, factory) {
		t.Fatalf("current %x before the host reset, want %x", got, factory)
	}
	// A firmware start alone does not apply the VF count.
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	restarted, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer restarted.Close()
	if err := restarted.ApplyNVConfig(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := readNV(t, restarted, NVGlobalPCI, 12, true); !bytes.Equal(got, factory) {
		t.Fatalf("current %x after a firmware start only, want %x", got, factory)
	}
	if _, err := restarted.Activate(t.Context(), 1); err != nil {
		t.Fatal(err)
	}
	if got := readNV(t, restarted, NVGlobalPCI, 12, true); !bytes.Equal(got, vfs) {
		t.Fatalf("current %x after the host reset, want %x", got, vfs)
	}
}
