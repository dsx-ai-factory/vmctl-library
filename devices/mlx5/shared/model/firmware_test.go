// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"math/bits"
	"testing"
)

func TestModeledFirmwareReadbackAndReset(t *testing.T) {
	m, _ := newTestModel(t)
	if err := m.SetFirmware("82.48.1886", "MT_0000001774"); err != nil {
		t.Fatal(err)
	}
	// Linux reads major in the low half and minor in the high half of fw_rev.
	for _, reset := range []bool{false, true} {
		if reset {
			m.Reset()
		}
		rev := bits.ReverseBytes32(uint32(m.Read(0, 4)))
		sub := bits.ReverseBytes32(uint32(m.Read(4, 4)))
		if rev&0xffff != 82 || rev>>16 != 48 || sub&0xffff != 1886 || sub>>16 != 5 {
			t.Fatalf("rev=%#x sub=%#x", rev, sub)
		}
		m.initialized = true
		out := firmware(t, m, 0x101, make([]byte, 16), 272)
		if string(out[256:269]) != "MT_0000001774" {
			t.Fatalf("board ID %q", out[256:272])
		}
	}
	if err := m.SetFirmware("82.48.bad", "MT_0000001774"); err == nil {
		t.Fatal("accepted malformed version")
	}
	if rev := bits.ReverseBytes32(uint32(m.Read(0, 4))); rev&0xffff != 82 {
		t.Fatal("bad update changed readback")
	}
}

func TestFirmwareReloadInitializationPreservesConfigAndNewerReset(t *testing.T) {
	m, _ := newTestModel(t)
	if err := m.SetFirmware("0.0.0", "MT_0000001774"); err != nil {
		t.Fatal(err)
	}
	m.BeginFirmwareReset()
	first := m.FirmwareToken()
	if bits.ReverseBytes32(uint32(m.Read(0x1fc, 4)))&0x80000000 == 0 {
		t.Fatal("reset did not expose initializing state")
	}
	m.BeginFirmwareReset()
	if err := m.LoadFirmware("82.48.1886", "MT_0000001774", first); err != nil {
		t.Fatal(err)
	}
	if bits.ReverseBytes32(uint32(m.Read(0x1fc, 4)))&0x80000000 == 0 {
		t.Fatal("stale completion cleared newer reset")
	}
	if err := m.LoadFirmware("82.48.1886", "MT_0000001774", m.FirmwareToken()); err != nil {
		t.Fatal(err)
	}
	if bits.ReverseBytes32(uint32(m.Read(0x1fc, 4)))&0x80000000 != 0 {
		t.Fatal("initialization did not finish")
	}
}
