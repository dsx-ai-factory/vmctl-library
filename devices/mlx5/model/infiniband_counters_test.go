// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"encoding/binary"
	"testing"
)

func TestInfiniBandCountersUseIBFieldsAndReset(t *testing.T) {
	m, _ := ibFirmwareFixture(t, 0x100)
	m.recordInfiniBandPacket(false, 256, false)
	m.recordInfiniBandPacket(true, 1024, false)
	m.recordInfiniBandPacket(false, 20, true)
	in := make([]byte, 32)
	out := firmware(t, m, 0x770, in, 528)
	for offset, want := range map[int]uint64{16: 1, 24: 20, 48: 1, 56: 256, 64: 1, 72: 1024, 144: 0, 160: 0} {
		if got := binary.BigEndian.Uint64(out[offset:]); got != want {
			t.Fatalf("offset%d got%d want%d", offset, got, want)
		}
	}
	in[24] = 0x80
	firmware(t, m, 0x770, in, 528)
	in[24] = 0
	if got := firmware(t, m, 0x770, in, 528); !allZero(got[16:]) {
		t.Fatal("counter baseline did not reset")
	}
	m.recordInfiniBandPacket(true, 256, false)
	if got := firmware(t, m, 0x770, in, 528); binary.BigEndian.Uint64(got[64:]) != 1 || binary.BigEndian.Uint64(got[72:]) != 256 {
		t.Fatal("lost post-baseline counters")
	}
	reg := make([]byte, 272)
	binary.BigEndian.PutUint16(reg[6:], 1)
	binary.BigEndian.PutUint16(reg[10:], 0x5008)
	reg[17] = 1
	reg[19] = 0x21
	got := firmware(t, m, 0x805, reg, 272)
	if got[0] != 0 || binary.BigEndian.Uint64(got[24+96:]) != 320 || binary.BigEndian.Uint64(got[24+112:]) != 2 {
		t.Fatalf("extended IB counters: %x", got)
	}
	reg[19] = 0x20
	got = firmware(t, m, 0x805, reg, 272)
	if got[0] != 0 || binary.BigEndian.Uint16(got[28:]) != 1 {
		t.Fatal("IB error counter missing")
	}
	reg[19] = 0
	got = firmware(t, m, 0x805, reg, 272)
	if got[0] == 0 {
		t.Fatal("IB profile advertised Ethernet counter group")
	}
	m.Reset()
	if m.ibCounters != (infiniBandCounters{}) {
		t.Fatal("reset retained counters")
	}
}

func TestInfiniBandBasicCountersSaturateWithoutReservedTrafficFields(t *testing.T) {
	m, _ := ibFirmwareFixture(t, 0x100)
	m.ibCounters.rxErrors.packets = 1 << 16
	m.ibCounters.txErrors.packets = ^uint64(0)
	m.recordInfiniBandPacket(false, 4096, false)
	m.recordInfiniBandPacket(true, 4096, false)
	in := make([]byte, 272)
	binary.BigEndian.PutUint16(in[6:8], 1)
	binary.BigEndian.PutUint16(in[10:12], 0x5008)
	in[17], in[19] = 1, 0x20
	out := firmware(t, m, 0x805, in, 272)
	data := out[24:]
	if out[0] != 0 || binary.BigEndian.Uint16(data[4:6]) != 0xffff || binary.BigEndian.Uint16(data[10:12]) != 0xffff {
		t.Fatal("basic IB error counters wrapped instead of saturating")
	}
	// Linux v7.0 ib_port_cntrs_grp_data_layout has no basic traffic fields;
	// these bytes are reserved. mlx5_ib reports traffic in extended counters.
	if !allZero(data[20:36]) {
		t.Fatal("basic IB counters populated reserved traffic positions")
	}
}
