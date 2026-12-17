// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package hws

import (
	"encoding/binary"
	"testing"

	"github.com/NVIDIA/vmctl/devices/mlx5/shared/ethernet"
)

func benchmarkUDPFrame(ipv6 bool) []byte {
	ipSize, ether := 20, uint16(0x0800)
	if ipv6 {
		ipSize, ether = 40, 0x86dd
	}
	frame := make([]byte, 14+ipSize+8+256)
	copy(frame[:12], []byte{2, 0, 0, 0, 0, 1, 2, 0, 0, 0, 0, 2})
	binary.BigEndian.PutUint16(frame[12:], ether)
	ip := frame[14:]
	if ipv6 {
		ip[0], ip[6], ip[7] = 0x6a, 17, 64
		binary.BigEndian.PutUint16(ip[4:], uint16(len(ip)-40))
		ip[23], ip[39] = 1, 2
	} else {
		ip[0], ip[1], ip[8], ip[9] = 0x45, 0xa3, 64, 17
		binary.BigEndian.PutUint16(ip[2:], uint16(len(ip)))
		copy(ip[12:20], []byte{10, 128, 0, 212, 10, 128, 0, 214})
	}
	udp := ip[ipSize:]
	binary.BigEndian.PutUint16(udp, 12345)
	binary.BigEndian.PutUint16(udp[2:], 4791)
	binary.BigEndian.PutUint16(udp[4:], uint16(len(udp)))
	return frame
}

func benchmarkParserFrames() map[string][]byte {
	ipv4, ipv6 := benchmarkUDPFrame(false), benchmarkUDPFrame(true)
	vlan := make([]byte, len(ipv4)+4)
	copy(vlan, ipv4[:12])
	copy(vlan[16:], ipv4[12:])
	binary.BigEndian.PutUint16(vlan[12:], 0x8100)
	binary.BigEndian.PutUint16(vlan[14:], 0xb123)
	vxlan := append([]byte(nil), ipv4[:42]...)
	vxlan = append(vxlan, 8, 0, 0, 0, 0, 0x1f, 0xc2, 0)
	vxlan = append(vxlan, ipv6...)
	binary.BigEndian.PutUint16(vxlan[16:], uint16(len(vxlan)-14))
	binary.BigEndian.PutUint16(vxlan[36:], 4789)
	binary.BigEndian.PutUint16(vxlan[38:], uint16(len(vxlan)-34))
	return map[string][]byte{"IPv4UDP": ipv4, "IPv6UDP": ipv6, "VLAN": vlan, "VXLAN": vxlan}
}

var parserMatchSink [512]byte

func BenchmarkPacketMatch(b *testing.B) {
	for name, frame := range benchmarkParserFrames() {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				parserMatchSink = ethernet.PacketMatch(frame)
			}
		})
	}
}

func BenchmarkPacketRefresh(b *testing.B) {
	for name, frame := range benchmarkParserFrames() {
		b.Run(name, func(b *testing.B) {
			p := Packet{Frame: frame, MaxFrame: 65536}
			var match [512]byte
			b.ReportAllocs()
			for b.Loop() {
				if !p.Refresh(&match) {
					b.Fatal("valid packet rejected")
				}
			}
			parserMatchSink = match
		})
	}
}
