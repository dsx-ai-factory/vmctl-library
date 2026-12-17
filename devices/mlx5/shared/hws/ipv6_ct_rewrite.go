// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package hws

import "encoding/binary"

// DOCA's IPv6 CT suffix pipe sets C2, C3[31:24], C6, the complete
// IPv6 tuple and both transport ports. TCP and UDP use distinct port IDs.
// Recognize this complete sequence before the NAT64 save classifier: its
// address SETs overlap NAT64's operations but do not save or replace headers.
var ipv6CTRewriteOps = [][8]byte{
	{0x10, 0x53, 0, 0}, {0x10, 0x54, 24, 8}, {0x10, 0x57, 0, 0},
	{0x10, 0xd, 0, 0}, {0x10, 0xe, 0, 0}, {0x10, 0xf, 0, 0}, {0x10, 0x10, 0, 0},
	{0x10, 0x11, 0, 0}, {0x10, 0x12, 0, 0}, {0x10, 0x13, 0, 0}, {0x10, 0x14, 0, 0},
	{0x10, 0xb, 0, 16}, {0x10, 0xc, 0, 16},
}

func isIPv6CTRewrite(ops [][8]byte) bool {
	if len(ops) != len(ipv6CTRewriteOps) {
		return false
	}
	for i, a := range ops {
		expected := ipv6CTRewriteOps[i]
		if i >= 11 && ops[11][1] == 8 {
			expected[1] = byte(8 + i - 11)
		}
		if a != expected {
			return false
		}
	}
	return true
}

func (p *Packet) applyIPv6CTRewrite(ops [][8]byte, args []byte, match *[512]byte) bool {
	ip, end, l4, proto, ok := boundedIP(p.Frame)
	if !ok || p.Frame[ip]>>4 != 6 || !validTransportHeader(p.Frame, l4, end, proto) ||
		len(args) != len(ipv6CTRewriteOps)*8 || p.MaxFrame > 0 && len(p.Frame) > p.MaxFrame {
		return false
	}
	if proto == 6 && ops[11][1] != 8 || proto == 17 && ops[11][1] != 0xb {
		return false
	}
	cs := l4 + 16
	if proto == 17 {
		cs = l4 + 6
		// IPv6 UDP requires a checksum and a complete bounded datagram.
		if int(binary.BigEndian.Uint16(p.Frame[l4+4:])) != end-l4 || binary.BigEndian.Uint16(p.Frame[cs:]) == 0 {
			return false
		}
	}
	frame := append([]byte(nil), p.Frame...)
	next := *match
	value := func(i int) uint32 { return binary.BigEndian.Uint32(args[i*8+4:]) }
	binary.BigEndian.PutUint32(next[228:], value(0))
	binary.BigEndian.PutUint32(next[224:], binary.BigEndian.Uint32(next[224:])&0x00ffffff|(value(1)&0xff)<<24)
	binary.BigEndian.PutUint32(next[212:], value(2))
	check := binary.BigEndian.Uint16(frame[cs:])
	for i := 0; i < 8; i++ {
		at := ip + 8 + i*4
		updated := value(i + 3)
		check = checksumDelta(check, binary.BigEndian.Uint32(frame[at:]), updated)
		binary.BigEndian.PutUint32(frame[at:], updated)
		binary.BigEndian.PutUint32(next[32+i*4:], updated)
	}
	for i := 0; i < 2; i++ {
		at := l4 + i*2
		updated := uint16(value(i + 11))
		check = checksumDelta(check, uint32(binary.BigEndian.Uint16(frame[at:])), uint32(updated))
		binary.BigEndian.PutUint16(frame[at:], updated)
	}
	if proto == 17 && check == 0 {
		check = 0xffff
	}
	binary.BigEndian.PutUint16(frame[cs:], check)
	source, dest := parserL2TcpSport, parserL2TcpDport
	if proto == 17 {
		source, dest = field("fte_match_set_lyr_2_4", "udp_sport"), field("fte_match_set_lyr_2_4", "udp_dport")
	}
	setField(next[:], source, uint64(uint16(value(11))))
	setField(next[:], dest, uint64(uint16(value(12))))
	p.Frame, p.Owned = frame, true
	*match = next
	return true
}
