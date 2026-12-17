// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"encoding/binary"
	"math/bits"
	"testing"
)

func TestEmbeddedFunctionOwnsHostEnableWithoutBorrowingDMA(t *testing.T) {
	m, _ := newTestModel(t)
	gate := false
	m.ConfigureFunction(true, true, 0x020009123456, func(v bool) { gate = v })
	if bits.ReverseBytes32(uint32(m.Read(0x1fc, 4)))&(1<<23) == 0 {
		t.Fatal("missing ECPU role")
	}
	local := make([]byte, 16)
	local[8] = 0x80
	if out := firmware(t, m, opEnableHCA, local, 12); out[0] != 0 {
		t.Fatalf("local enable %x", out)
	}
	m.initialized = true
	if out := firmware(t, m, opEnableHCA, make([]byte, 16), 12); out[0] != 0 || !gate {
		t.Fatalf("host enable %x gate %v", out, gate)
	}
	if out := firmware(t, m, opDisableHCA, make([]byte, 16), 12); out[0] != 0 || gate || !m.enabled || !m.initialized {
		t.Fatal("host disable affected local HCA")
	}
	foreign := make([]byte, 16)
	binary.BigEndian.PutUint16(foreign[10:], 1)
	if out := firmware(t, m, opEnableHCA, foreign, 12); out[0] == 0 || gate {
		t.Fatal("unsupported function enabled")
	}
	query := make([]byte, 16)
	query[8] = 0x80
	binary.BigEndian.PutUint16(query[6:], 1)
	if out := firmware(t, m, opQueryPages, query, 16); out[0] != 0 {
		t.Fatalf("ECPF page selector %x", out)
	}
	query[8] = 0
	if out := firmware(t, m, opQueryPages, query, 16); out[0] == 0 {
		t.Fatal("accepted host page ownership")
	}
	caps := m.maximumCaps()
	if get(caps[:], "cmd_hca_cap", "vhca_id") != 2 || get(caps[:], "cmd_hca_cap", "eswitch_manager") != 0 {
		t.Fatal("ECPF capabilities")
	}
	gate = true
	m.Reset()
	if gate {
		t.Fatal("reset retained host grant")
	}
	if bits.ReverseBytes32(uint32(m.Read(0x1fc, 4)))&(1<<23) == 0 {
		t.Fatal("reset lost role")
	}
}

type gateLink struct{ tx, rx int }

func (l *gateLink) TryTransmit([]byte) bool    { l.tx++; return true }
func (l *gateLink) TryReceive() ([]byte, bool) { l.rx++; return []byte{1}, true }
func TestManagedHostGatesAllPacketTransport(t *testing.T) {
	m, _ := newTestModel(t)
	m.ConfigureFunction(false, true, 9, nil)
	link := &gateLink{}
	m.SetPacketLink(link)
	if bits.ReverseBytes32(uint32(m.Read(0x1fc, 4)))&(1<<31) == 0 {
		t.Fatal("host ready without grant")
	}
	if m.link.TryTransmit([]byte{1}) {
		t.Fatal("TX before grant")
	}
	if _, ok := m.link.TryReceive(); ok {
		t.Fatal("RX before grant")
	}
	if link.tx != 0 || link.rx != 0 {
		t.Fatal("transport touched before grant")
	}
	if err := m.SetHostEnabled(true); err != nil {
		t.Fatal(err)
	}
	if !m.link.TryTransmit([]byte{1}) {
		t.Fatal("TX blocked after grant")
	}
	if _, ok := m.link.TryReceive(); !ok {
		t.Fatal("RX blocked after grant")
	}
	if err := m.SetHostEnabled(false); err != nil {
		t.Fatal(err)
	}
	if m.link.TryTransmit([]byte{1}) || link.tx != 1 {
		t.Fatal("revoked grant still transmits")
	}
}

func TestEmbeddedInventoryTracksHostPolicy(t *testing.T) {
	m, _ := newTestModel(t)
	m.ConfigureFunction(true, true, 9, func(bool) {})
	query := func(disabled byte) {
		t.Helper()
		out := firmware(t, m, 0x740, make([]byte, 16), 128)
		if out[0] != 0 || out[17] != disabled || binary.BigEndian.Uint32(out[18:]) != 0 {
			t.Fatalf("wrong PF policy or phantom VFs: %x", out)
		}
	}
	query(1)
	m.initialized = true
	for _, op := range []uint16{opEnableHCA, opDisableHCA, opEnableHCA} {
		if out := firmware(t, m, op, make([]byte, 16), 12); out[0] != 0 {
			t.Fatalf("command %x: %x", op, out)
		}
		disabled := byte(1)
		if op == opEnableHCA {
			disabled = 0
		}
		query(disabled)
	}
	m.Reset()
	query(1)
	host, _ := newTestModel(t)
	for _, managed := range []bool{false, true} {
		host.ConfigureFunction(false, managed, 9, nil)
		if out := firmware(t, host, 0x740, make([]byte, 16), 128); out[0] != 2 {
			t.Fatal("host gained management inventory")
		}
	}
}

func TestInventoryDEVXRequiresLiveContextAndEmbeddedRole(t *testing.T) {
	for _, embedded := range []bool{false, true} {
		m, _ := newTestModel(t)
		m.ConfigureFunction(embedded, true, 9, func(bool) {})
		in := make([]byte, 16)
		binary.BigEndian.PutUint16(in[2:], 2)
		if out := firmware(t, m, 0x740, in, 128); out[0] != 3 {
			t.Fatal("unknown DEVX context accepted")
		}
		m.userContexts[2] = true
		out := firmware(t, m, 0x740, in, 128)
		expected := byte(2)
		if embedded {
			expected = 0
		}
		if out[0] != expected {
			t.Fatalf("embedded=%v status=%x", embedded, out[0])
		}
		delete(m.userContexts, 2)
		if out := firmware(t, m, 0x740, in, 128); out[0] != 3 {
			t.Fatal("destroyed DEVX context accepted")
		}
	}
}

func TestESwitchManagerOptInRoleAndLifetime(t *testing.T) {
	for _, embedded := range []bool{false, true} {
		m, _ := newTestModel(t)
		m.ConfigureFunction(embedded, true, 9, nil)
		m.ConfigureESwitchManager(true)
		check := func() {
			t.Helper()
			maximum := m.maximumCaps()
			for _, caps := range [][256]byte{m.caps, maximum} {
				for _, name := range []string{"eswitch_manager", "vport_group_manager"} {
					want := uint64(0)
					if embedded {
						want = 1
					}
					if get(caps[:], "cmd_hca_cap", name) != want {
						t.Fatal(embedded, name)
					}
				}
			}
		}
		check()
		m.enabled = true
		m.ConfigureESwitchManager(false)
		check()
		m.Reset()
		check()
		if m.hostEnabled {
			t.Fatal("reset retained host grant")
		}
	}
}
