// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: Apache-2.0
// Package roce encodes the bounded IPv4 RoCEv2 RC wire format.
package roce

import (
	"encoding/binary"
	"fmt"
	"hash/crc32"
)

const (
	WriteFirst  = 6
	WriteMiddle = 7
	WriteLast   = 8
	WriteOnly   = 10
	Ack         = 17
)

type Packet struct {
	SourceMAC, DestinationMAC [6]byte
	SourceIP, DestinationIP   [4]byte
	Opcode                    byte
	QPN, PSN                  uint32
	AckRequest                bool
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
func icrc(b []byte) uint32 {
	// Invariant CRC covers eight all-ones pseudo-LRH bytes and the IP packet.
	c := make([]byte, 8+len(b))
	for i := range 8 {
		c[i] = 255
	}
	copy(c[8:], b)
	c[9] = 255
	c[16] = 255
	c[18] = 255
	c[19] = 255 // IPv4 TOS, TTL, checksum
	c[34] = 255
	c[35] = 255 // UDP checksum
	c[40] = 255 // reserved byte above BTH destination QPN
	return crc32.ChecksumIEEE(c)
}
func Encode(p Packet) ([]byte, error) {
	extension := 0
	switch p.Opcode {
	case WriteFirst, WriteOnly:
		extension = 16
	case WriteMiddle, WriteLast:
	case Ack:
		extension = 4
	default:
		return nil, fmt.Errorf("unsupported RoCE opcode %#x", p.Opcode)
	}
	if p.QPN > 0xffffff || p.PSN > 0xffffff || len(p.Payload) > 4096 {
		return nil, fmt.Errorf("RoCE packet exceeds QPN, PSN, or payload bounds")
	}
	pad := (-len(p.Payload)) & 3
	b := make([]byte, 14+20+8+12+extension+len(p.Payload)+pad+4)
	copy(b, p.DestinationMAC[:])
	copy(b[6:], p.SourceMAC[:])
	binary.BigEndian.PutUint16(b[12:], 0x800)
	ip := b[14:34]
	ip[0] = 0x45
	binary.BigEndian.PutUint16(ip[2:], uint16(len(b)-14))
	ip[6] = 0x40
	ip[8] = 64
	ip[9] = 17
	copy(ip[12:], p.SourceIP[:])
	copy(ip[16:], p.DestinationIP[:])
	binary.BigEndian.PutUint16(ip[10:], checksum(ip))
	udp := b[34:42]
	binary.BigEndian.PutUint16(udp, 49152)
	binary.BigEndian.PutUint16(udp[2:], 4791)
	binary.BigEndian.PutUint16(udp[4:], uint16(len(b)-34))
	h := b[42:54]
	h[0] = p.Opcode
	h[1] = byte(pad << 4)
	h[2] = 255
	h[3] = 255
	binary.BigEndian.PutUint32(h[4:], p.QPN)
	binary.BigEndian.PutUint32(h[8:], p.PSN)
	if p.AckRequest {
		h[8] |= 128
	}
	if extension == 16 {
		binary.BigEndian.PutUint64(b[54:], p.Address)
		binary.BigEndian.PutUint32(b[62:], p.Key)
		binary.BigEndian.PutUint32(b[66:], p.Length)
	}
	if p.Opcode == Ack {
		binary.BigEndian.PutUint32(b[54:], p.MSN&0xffffff)
		b[54] = p.Syndrome
	}
	copy(b[54+extension:], p.Payload)
	binary.LittleEndian.PutUint32(b[len(b)-4:], icrc(b[14:len(b)-4]))
	return b, nil
}
func IsPacket(b []byte) bool {
	return len(b) >= 42 && binary.BigEndian.Uint16(b[12:]) == 0x800 && b[14] == 0x45 && b[23] == 17 && binary.BigEndian.Uint16(b[36:]) == 4791
}
func Decode(b []byte) (Packet, error) {
	p := Packet{}
	if !IsPacket(b) || len(b) < 58 {
		return p, fmt.Errorf("invalid IPv4 RoCEv2 frame")
	}
	n := int(binary.BigEndian.Uint16(b[16:])) + 14
	if n > len(b) || n < 58 || int(binary.BigEndian.Uint16(b[38:])) != n-34 || binary.BigEndian.Uint16(b[20:])&0x3fff != 0 {
		return p, fmt.Errorf("invalid RoCE lengths or fragmentation")
	}
	b = b[:n]
	if checksum(b[14:34]) != 0 || binary.LittleEndian.Uint32(b[n-4:]) != icrc(b[14:n-4]) {
		return p, fmt.Errorf("invalid RoCE checksum")
	}
	copy(p.DestinationMAC[:], b[:6])
	copy(p.SourceMAC[:], b[6:12])
	copy(p.SourceIP[:], b[26:30])
	copy(p.DestinationIP[:], b[30:34])
	p.Opcode = b[42]
	p.QPN = binary.BigEndian.Uint32(b[46:50]) & 0xffffff
	p.PSN = binary.BigEndian.Uint32(b[50:54]) & 0xffffff
	p.AckRequest = b[50]&128 != 0
	extension := 0
	switch p.Opcode {
	case WriteFirst, WriteOnly:
		extension = 16
	case WriteMiddle, WriteLast:
	case Ack:
		extension = 4
	default:
		return p, fmt.Errorf("unsupported RoCE opcode %#x", p.Opcode)
	}
	end := n - 4 - int((b[43]>>4)&3)
	start := 54 + extension
	if end < start {
		return p, fmt.Errorf("truncated RoCE transport header")
	}
	if extension == 16 {
		p.Address = binary.BigEndian.Uint64(b[54:])
		p.Key = binary.BigEndian.Uint32(b[62:])
		p.Length = binary.BigEndian.Uint32(b[66:])
	}
	if p.Opcode == Ack {
		p.Syndrome = b[54]
		p.MSN = binary.BigEndian.Uint32(b[54:]) & 0xffffff
	}
	p.Payload = b[start:end]
	return p, nil
}
