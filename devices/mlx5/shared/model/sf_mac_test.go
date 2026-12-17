// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package model

import "testing"

// sfManager selects the same production model as the rest of the profile tests.
// Query through both the manager and the child, as devlink and the SF driver do.
func querySFTestMAC(t *testing.T, m *Model, function uint16) [6]byte {
	t.Helper()
	in := sfRequest(function, 16)
	in[8] = 0x80
	out := firmware(t, m, 0x754, in, 272)
	if out[0] != 0 {
		t.Fatalf("query SF %x: status %d", function, out[0])
	}
	mac := [6]byte(out[262:268])
	child := m.sfFor(function).model
	local := firmware(t, child, 0x754, make([]byte, 16), 272)
	if local[0] != 0 || [6]byte(local[262:268]) != mac {
		t.Fatalf("SF %x manager MAC %x differs from child query %x", function, mac, local)
	}
	return mac
}

func TestSFDefaultMACsAreUniqueAndStable(t *testing.T) {
	m, _ := sfManager(t)
	parent := [6]byte{2, 0x12, 0x34, 0x56, 0x78, 0xff}
	m.SetMAC(parent)
	seen := map[[6]byte]bool{parent: true}
	for i := uint16(0); i < MaxSFs; i++ {
		function := uint16(SFBaseID) + i
		request := sfRequest(function, 16)
		mustCommand(t, m, opAllocSF, request)
		mac := querySFTestMAC(t, m, function)
		if seen[mac] || mac[0]&3 != 2 {
			t.Fatalf("SF %d default MAC %x is duplicated or not local unicast", i, mac)
		}
		seen[mac] = true
		m.sfs[i].model.Reset()
		if got := querySFTestMAC(t, m, function); got != mac {
			t.Fatalf("SF %d reset changed MAC: %x -> %x", i, mac, got)
		}
		mustCommand(t, m, opDeallocSF, request)
		mustCommand(t, m, opAllocSF, request)
		if got := querySFTestMAC(t, m, function); got != mac {
			t.Fatalf("SF %d reallocation changed MAC: %x -> %x", i, mac, got)
		}
	}
}

func TestSFDefaultMACsAcrossCardsAndPlanes(t *testing.T) {
	physical := make(map[[6]byte]string)
	var parents [][6]byte
	probe, _ := sfManager(t)
	planes := byte(2)
	if probe.connectX9 {
		planes = 4
	}
	// Adjacent board addresses are valid and used by existing device fixtures.
	for card := byte(1); card <= 2; card++ {
		for plane := byte(0); plane < planes; plane++ {
			host := [6]byte{2, 0, 0, 9, (plane >> 1) << 7, card ^ ((plane & 1) << 6)}
			physical[host] = "host PF"
			manager := host
			manager[5] ^= 0x80
			physical[manager] = "ECPF"
			parents = append(parents, manager)
		}
	}
	seen := make(map[[6]byte]bool)
	for _, parent := range parents {
		m, _ := sfManager(t)
		m.SetMAC(parent)
		for slot := uint16(0); slot < MaxSFs; slot++ {
			function := uint16(SFBaseID) + slot
			mustCommand(t, m, opAllocSF, sfRequest(function, 16))
			mac := querySFTestMAC(t, m, function)
			if kind, exists := physical[mac]; exists {
				t.Fatalf("parent %x SF %d duplicates %s MAC %x", parent, slot, kind, mac)
			}
			if seen[mac] {
				t.Fatalf("parent %x SF %d duplicates another SF MAC %x", parent, slot, mac)
			}
			seen[mac] = true
		}
		m.Reset()
	}
}
