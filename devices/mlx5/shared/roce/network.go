// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
package roce

import (
	"encoding/binary"
	"fmt"
	"hash/crc32"
)

func packetICRC(b []byte, version1 bool) uint32 {
	if !version1 {
		return icrc(b)
	}
	// The absent LRH contributes eight all-one bytes. GRH traffic class,
	// flow label and hop limit, plus the BTH reserved QPN byte, are invariant.
	var h [8 + 40 + 12]byte
	for i := range 8 {
		h[i] = 255
	}
	copy(h[8:], b[:52])
	h[8] |= 15
	h[9], h[10], h[11], h[15], h[52] = 255, 255, 255, 255, 255
	crc := crc32.ChecksumIEEE(h[:])
	return crc32.Update(crc, crc32.IEEETable, b[52:])
}

func decodeNetwork(b []byte) (Packet, int, int, error) {
	p := Packet{}
	fail := func(msg string) (Packet, int, int, error) { return p, 0, 0, fmt.Errorf("invalid RoCE %s", msg) }
	if !IsPacket(b) {
		return fail("Ethernet header")
	}
	copy(p.DestinationMAC[:], b[:6])
	copy(p.SourceMAC[:], b[6:12])
	if binary.BigEndian.Uint16(b[12:]) == 0x8915 {
		if len(b) < 70 || b[14]>>4 != 6 || b[20] != 0x1b {
			return fail("GRH")
		}
		n := 54 + int(binary.BigEndian.Uint16(b[18:]))
		if n < 70 || n > len(b) {
			return fail("GRH length")
		}
		if binary.LittleEndian.Uint32(b[n-4:]) != packetICRC(b[14:n-4], true) {
			return fail("ICRC")
		}
		p.Version1 = true
		tc := byte(binary.BigEndian.Uint32(b[14:]) >> 20)
		p.DSCP, p.ECN = tc>>2, tc&3
		p.FlowLabel = binary.BigEndian.Uint32(b[14:]) & 0xfffff
		p.HopLimit = b[21]
		copy(p.SourceGID[:], b[22:38])
		copy(p.DestinationGID[:], b[38:54])
		// Compatibility views for connected IPv4 paths and congestion accounting.
		copy(p.SourceIP[:], p.SourceGID[12:])
		copy(p.DestinationIP[:], p.DestinationGID[12:])
		return p, n, 54, nil
	}
	if len(b) < 58 {
		return fail("IPv4 header")
	}
	n := int(binary.BigEndian.Uint16(b[16:])) + 14
	if n > len(b) || n < 58 || int(binary.BigEndian.Uint16(b[38:])) != n-34 || binary.BigEndian.Uint16(b[20:])&0x3fff != 0 {
		return fail("lengths or fragmentation")
	}
	if checksum(b[14:34]) != 0 || binary.LittleEndian.Uint32(b[n-4:]) != icrc(b[14:n-4]) {
		return fail("checksum")
	}
	copy(p.SourceIP[:], b[26:30])
	copy(p.DestinationIP[:], b[30:34])
	p.DSCP, p.ECN = b[15]>>2, b[15]&3
	p.SourcePort = binary.BigEndian.Uint16(b[34:])
	return p, n, 42, nil
}
