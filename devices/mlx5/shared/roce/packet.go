// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT
// Package roce encodes the bounded RoCEv1 and IPv4 RoCEv2 RC and UD wire formats, plus RoCEv2 CNP.
package roce

import (
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"slices"
)

const (
	WriteFirst  = 6
	WriteMiddle = 7
	WriteLast   = 8
	WriteOnly   = 10
	Ack         = 17
	UDSendOnly  = 0x64 // Public PCC NP response transport.
	// RoCEv2 CNP operation, as emitted by scapy.contrib.roce.cnp.
	CNP = 0x81
)

type Packet struct {
	// Version1 selects Ethernet/GRH framing. The zero value retains IPv4/UDP.
	Version1                  bool
	SourceGID, DestinationGID [16]byte
	FlowLabel                 uint32
	HopLimit                  byte
	SourceMAC, DestinationMAC [6]byte
	SourceIP, DestinationIP   [4]byte
	Opcode                    byte
	DSCP, ECN                 byte
	QPN, PSN                  uint32
	AckRequest, Solicited     bool
	QKey, SourceQPN           uint32
	SourcePort                uint16
	Address                   uint64
	Key, Length               uint32
	Syndrome                  byte
	MSN                       uint32
	Payload                   []byte
}

func checksum(b []byte) uint16 {
	var s uint32
	for len(b) >= 2 {
		s += uint32(binary.BigEndian.Uint16(b))
		b = b[2:]
	}
	if len(b) > 0 {
		s += uint32(b[0]) << 8
	}
	for s>>16 != 0 {
		s = s&65535 + s>>16
	}
	return ^uint16(s)
}

// Four-byte folding keeps the small invariant header allocation-free without
// making ACK checksums pay for a byte-at-a-time dependency chain. This table is
// initialized once and shared read-only by all device instances.
var icrcHeaderTable = func() [4][256]uint32 {
	var tables [4][256]uint32
	tables[0] = *crc32.IEEETable
	for n := 1; n < len(tables); n++ {
		for i, previous := range tables[n-1] {
			tables[n][i] = tables[0][byte(previous)] ^ (previous >> 8)
		}
	}
	return tables
}()

func icrc(b []byte) uint32 {
	// Only the fixed IP/UDP/BTH header contains invariant fields. Keep that
	// prefix on the stack and feed the unmodified remainder directly to CRC.
	var header [8 + 40]byte
	for i := range 8 {
		header[i] = 255
	}
	copy(header[8:], b[:40])
	header[9] = 255
	header[16] = 255
	header[18] = 255
	header[19] = 255 // IPv4 TOS, TTL, checksum
	header[34] = 255
	header[35] = 255 // UDP checksum
	header[40] = 255 // reserved byte above BTH destination QPN
	// crc32's architecture-dispatch helpers let a local slice escape. Fold
	// this short prefix directly, then use the accelerated helper for payload.
	crc := ^uint32(0)
	for i := 0; i < len(header); i += 4 {
		crc ^= binary.LittleEndian.Uint32(header[i:])
		crc = icrcHeaderTable[3][byte(crc)] ^ icrcHeaderTable[2][byte(crc>>8)] ^
			icrcHeaderTable[1][byte(crc>>16)] ^ icrcHeaderTable[0][byte(crc>>24)]
	}
	return crc32.Update(^crc, crc32.IEEETable, b[40:])
}
func Encode(p Packet) ([]byte, error) { return AppendEncode(nil, p) }

// AppendEncode appends a wire frame to dst. Payload must not overlap the
// destination region being appended. Validation errors leave dst unchanged.
func AppendEncode(dst []byte, p Packet) ([]byte, error) {
	if p.DSCP > 63 || p.ECN > 3 || p.FlowLabel > 0xfffff {
		return nil, fmt.Errorf("RoCE traffic class exceeds DSCP or ECN bounds")
	}
	extension := 0
	switch p.Opcode {
	case WriteFirst, WriteOnly, CNP:
		extension = 16
	case WriteMiddle, WriteLast:
	case Ack:
		extension = 4
	case UDSendOnly:
		extension = 8
	default:
		return nil, fmt.Errorf("unsupported RoCE opcode %#x", p.Opcode)
	}
	if p.SourceQPN > 0xffffff || p.QPN > 0xffffff || p.PSN > 0xffffff || len(p.Payload) > 4096 {
		return nil, fmt.Errorf("RoCE packet exceeds QPN, PSN, or payload bounds")
	}
	if p.Opcode == CNP && (p.Version1 || p.PSN != 0 || p.AckRequest || p.Solicited || len(p.Payload) != 0) {
		return nil, fmt.Errorf("CNP has no PSN, ACK request, or payload")
	}
	pad := (-len(p.Payload)) & 3
	start := len(dst)
	transport := 42
	if p.Version1 {
		transport = 54
	}
	size := transport + 12 + extension + len(p.Payload) + pad + 4
	dst = slices.Grow(dst, size)
	dst = dst[:start+size]
	clear(dst[start:])
	b := dst[start:]
	copy(b, p.DestinationMAC[:])
	copy(b[6:], p.SourceMAC[:])
	if p.Version1 {
		binary.BigEndian.PutUint16(b[12:], 0x8915)
		g := b[14:54]
		binary.BigEndian.PutUint32(g, 6<<28|uint32(p.DSCP<<2|p.ECN)<<20|p.FlowLabel)
		binary.BigEndian.PutUint16(g[4:], uint16(len(b)-54))
		g[6] = 0x1b
		g[7] = p.HopLimit
		if g[7] == 0 {
			g[7] = 64
		}
		copy(g[8:24], p.SourceGID[:])
		copy(g[24:40], p.DestinationGID[:])
	} else {
		binary.BigEndian.PutUint16(b[12:], 0x800)
		ip := b[14:34]
		ip[0] = 0x45
		ip[1] = p.DSCP<<2 | p.ECN
		binary.BigEndian.PutUint16(ip[2:], uint16(len(b)-14))
		ip[6] = 0x40
		ip[8] = 64
		ip[9] = 17
		copy(ip[12:], p.SourceIP[:])
		copy(ip[16:], p.DestinationIP[:])
		binary.BigEndian.PutUint16(ip[10:], checksum(ip))
		udp := b[34:42]
		sourcePort := p.SourcePort
		if sourcePort == 0 {
			sourcePort = 49152
		}
		binary.BigEndian.PutUint16(udp, sourcePort)
		binary.BigEndian.PutUint16(udp[2:], 4791)
		binary.BigEndian.PutUint16(udp[4:], uint16(len(b)-34))
	}
	h := b[transport : transport+12]
	h[0] = p.Opcode
	h[1] = byte(pad << 4)
	if p.Solicited {
		h[1] |= 0x40
	}
	h[2] = 255
	h[3] = 255
	binary.BigEndian.PutUint32(h[4:], p.QPN)
	binary.BigEndian.PutUint32(h[8:], p.PSN)
	if p.Opcode == CNP {
		h[4] |= 0x40 // Backward explicit congestion notification.
	}
	if p.AckRequest {
		h[8] |= 128
	}
	if p.Opcode == WriteFirst || p.Opcode == WriteOnly {
		binary.BigEndian.PutUint64(b[transport+12:], p.Address)
		binary.BigEndian.PutUint32(b[transport+20:], p.Key)
		binary.BigEndian.PutUint32(b[transport+24:], p.Length)
	}
	if p.Opcode == UDSendOnly {
		binary.BigEndian.PutUint32(b[transport+12:], p.QKey)
		binary.BigEndian.PutUint32(b[transport+16:], p.SourceQPN)
	}
	if p.Opcode == Ack {
		binary.BigEndian.PutUint32(b[transport+12:], p.MSN&0xffffff)
		b[transport+12] = p.Syndrome
	}
	copy(b[transport+12+extension:], p.Payload)
	binary.LittleEndian.PutUint32(b[len(b)-4:], packetICRC(b[14:len(b)-4], p.Version1))
	return dst, nil
}
func IsPacket(b []byte) bool {
	return len(b) >= 14 && binary.BigEndian.Uint16(b[12:]) == 0x8915 || len(b) >= 42 && binary.BigEndian.Uint16(b[12:]) == 0x800 && b[14] == 0x45 && b[23] == 17 && binary.BigEndian.Uint16(b[36:]) == 4791
}
func Decode(b []byte) (Packet, error) {
	p, n, transport, err := decodeNetwork(b)
	if err != nil {
		return p, err
	}
	b = b[:n]
	h := b[transport : transport+12]
	p.Opcode = h[0]
	p.QPN = binary.BigEndian.Uint32(h[4:8]) & 0xffffff
	p.PSN = binary.BigEndian.Uint32(h[8:12]) & 0xffffff
	p.AckRequest = h[8]&128 != 0
	p.Solicited = h[1]&0x40 != 0
	extension := 0
	switch p.Opcode {
	case WriteFirst, WriteOnly, CNP:
		extension = 16
	case WriteMiddle, WriteLast:
	case Ack:
		extension = 4
	case UDSendOnly:
		extension = 8
	default:
		return p, fmt.Errorf("unsupported RoCE opcode %#x", p.Opcode)
	}
	end := n - 4 - int((h[1]>>4)&3)
	start := transport + 12 + extension
	if end < start {
		return p, fmt.Errorf("truncated RoCE transport header")
	}
	if p.Opcode == WriteFirst || p.Opcode == WriteOnly {
		p.Address = binary.BigEndian.Uint64(b[transport+12:])
		p.Key = binary.BigEndian.Uint32(b[transport+20:])
		p.Length = binary.BigEndian.Uint32(b[transport+24:])
	}
	if p.Opcode == UDSendOnly {
		if b[transport+16] != 0 {
			return p, fmt.Errorf("invalid UD source QPN reserved bits")
		}
		p.QKey = binary.BigEndian.Uint32(b[transport+12:])
		p.SourceQPN = binary.BigEndian.Uint32(b[transport+16:])
	}
	if p.Opcode == Ack {
		p.Syndrome = b[transport+12]
		p.MSN = binary.BigEndian.Uint32(b[transport+12:]) & 0xffffff
	}
	if p.Opcode == CNP && (p.Version1 || end != start || h[1] != 0 || p.PSN != 0 || p.AckRequest) {
		return p, fmt.Errorf("invalid CNP framing")
	}
	// Reserved CNP bytes are ignored on receive.
	p.Payload = b[start:end]
	return p, nil
}
