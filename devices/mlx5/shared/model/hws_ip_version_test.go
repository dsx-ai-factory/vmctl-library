// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package model

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestKernelIPVersionSelectorQueued(t *testing.T) {
	m, mem, link, sq, oldRTC, root := gtaFixture(t)
	def := hwsRequest(0, hwsDefiner, 0, 144)
	def[35] = 61
	def[68], def[136] = 56, 0xf0
	did := mustCommand(t, m, 0xa00, def)
	req := hwsRequest(0, hwsRTC, 0, 144)
	copy(req[16:], m.hwsLeaves[resourceKey{hwsRTC, oldRTC}].context[:])
	binary.BigEndian.PutUint32(req[44:], did)
	rtc := mustCommand(t, m, 0xa00, req)
	mustCommand(t, m, 0x93c, rtcBind(0, root, 0, rtc))
	ipv4 := patternUDP(t)
	w := gtaWQE(sq, rtc, 0, false, ipv4)
	clear(w[96:])
	w[120] = 0x40
	postGTA(t, m, mem, sq, w)
	gtaRoot(t, m, root)
	m.forwardManaged(hostVport, 0, ipv4)
	if len(link.tx) != 1 || !bytes.Equal(link.tx[0], ipv4) {
		t.Fatal("IPv4 selector did not forward")
	}
	ipv6 := make([]byte, 74)
	copy(ipv6, ipv4[:14])
	binary.BigEndian.PutUint16(ipv6[12:], 0x86dd)
	ipv6[14] = 0x60
	ipv6[20] = 59
	m.forwardManaged(hostVport, 0, ipv6)
	if len(link.tx) != 1 {
		t.Fatal("IPv6 matched IPv4 selector")
	}
	binary.BigEndian.PutUint32(mem.data[0x30000:], m.cqs[1].producer)
	del := gtaWQE(sq, rtc, 2, true, ipv4)
	clear(del[96:])
	del[120] = 0x40
	postGTA(t, m, mem, sq, del)
	m.forwardManaged(hostVport, 0, ipv4)
	if len(link.tx) != 1 {
		t.Fatal("deleted rule still forwards")
	}
}

func TestKernelFragmentSelectorQueued(t *testing.T) {
	m, mem, link, sq, oldRTC, root := gtaFixture(t)
	def := hwsRequest(0, hwsDefiner, 0, 144)
	def[35] = 61
	def[68], def[136] = 100, 0x02
	did := mustCommand(t, m, 0xa00, def)
	req := hwsRequest(0, hwsRTC, 0, 144)
	copy(req[16:], m.hwsLeaves[resourceKey{hwsRTC, oldRTC}].context[:])
	binary.BigEndian.PutUint32(req[44:], did)
	rtc := mustCommand(t, m, 0xa00, req)
	mustCommand(t, m, 0x93c, rtcBind(0, root, 0, rtc))
	ipv4 := patternUDP(t)
	binary.BigEndian.PutUint16(ipv4[20:22], 0x2000)
	w := gtaWQE(sq, rtc, 0, false, ipv4)
	clear(w[96:])
	w[120] = 0x02
	postGTA(t, m, mem, sq, w)
	gtaRoot(t, m, root)
	m.forwardManaged(hostVport, 0, ipv4)
	if len(link.tx) != 1 || !bytes.Equal(link.tx[0], ipv4) {
		t.Fatal("fragment selector did not forward")
	}
	plain := append([]byte(nil), ipv4...)
	binary.BigEndian.PutUint16(plain[20:22], 0x4000) // DF alone is not fragmentation.
	m.forwardManaged(hostVport, 0, plain)
	if len(link.tx) != 1 {
		t.Fatal("unfragmented packet matched fragment rule")
	}
	last := append([]byte(nil), ipv4...)
	binary.BigEndian.PutUint16(last[20:22], 1) // Non-first final fragment, MF clear.
	m.forwardManaged(hostVport, 0, last)
	if len(link.tx) != 2 || !bytes.Equal(link.tx[1], last) {
		t.Fatal("final fragment did not forward")
	}
	binary.BigEndian.PutUint32(mem.data[0x30000:], m.cqs[1].producer)
	del := gtaWQE(sq, rtc, 2, true, ipv4)
	clear(del[96:])
	del[120] = 0x02
	postGTA(t, m, mem, sq, del)
	m.forwardManaged(hostVport, 0, ipv4)
	if len(link.tx) != 2 {
		t.Fatal("deleted rule still forwards")
	}
}
