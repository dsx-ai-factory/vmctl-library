// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package hws

import (
	"encoding/binary"

	"github.com/NVIDIA/vmctl/devices/mlx5/shared/ethernet"
)

// DOCA's default entropy prediction packs dst16, src16, protocol, dstport,
// srcport; IPv4 addresses occupy the low4 bytes. mlx5dr_crc16_calc uses
// polynomial0x100b, zero seed, MSB-first. Current entropy/RoCE capabilities
// select the whole16-bit result, without an invented ephemeral-port range.
func encapEntropy(frame []byte) (uint16, bool) {
	// The primary flow_hw_calc_encap_hash leaves non-IP tuples zero. Bound
	// this model's non-IP support to complete Ethernet/IPv4 ARP requests/replies.
	if len(frame) >= 14 {
		at, ether := 14, binary.BigEndian.Uint16(frame[12:])
		if (ether == 0x8100 || ether == 0x88a8) && len(frame) >= 18 {
			at, ether = 18, binary.BigEndian.Uint16(frame[16:])
		}
		if ether == 0x806 {
			if len(frame)-at < 28 {
				return 0, false
			}
			arp := frame[at:]
			op := binary.BigEndian.Uint16(arp[6:])
			return 0, binary.BigEndian.Uint16(arp) == 1 && binary.BigEndian.Uint16(arp[2:]) == 0x800 && arp[4] == 6 && arp[5] == 4 && (op == 1 || op == 2)
		}
	}
	ip, end, l4, proto, ok := boundedIP(frame)
	if !ok {
		return 0, false
	}
	switch proto {
	case 6, 17:
		if !validTransportHeader(frame, l4, end, proto) {
			return 0, false
		}
	case 47:
		// Hash the outer IP tuple with zero ports; keep key/payload opaque.
		if ethernet.GREEthernet(frame) == nil {
			return 0, false
		}
	case 1:
		if frame[ip]>>4 != 4 || end-l4 < 8 {
			return 0, false
		}
	case 58:
		if frame[ip]>>4 != 6 || end-l4 < 8 {
			return 0, false
		}
		// Fixed ND headers must fit inside the declared IPv6 payload. Options
		// stay opaque: this action encapsulates rather than interpreting ND.
		n := 8
		switch frame[l4] {
		case 134:
			n = 16
		case 135, 136:
			n = 24
		case 137:
			n = 40
		}
		if end-l4 < n {
			return 0, false
		}
	default:
		return 0, false
	}
	var tuple [37]byte
	if frame[ip]>>4 == 4 {
		if frame[ip+6]&0x80 != 0 {
			return 0, false
		}
		copy(tuple[12:16], frame[ip+16:ip+20])
		copy(tuple[28:32], frame[ip+12:ip+16])
	} else {
		copy(tuple[:16], frame[ip+24:ip+40])
		copy(tuple[16:32], frame[ip+8:ip+24])
	}
	tuple[32] = proto
	// ICMP identifiers/checksums are not transport ports.
	if proto == 6 || proto == 17 {
		copy(tuple[33:35], frame[l4+2:l4+4])
		copy(tuple[35:37], frame[l4:l4+2])
	}
	var crc uint16
	for _, b := range tuple {
		crc ^= uint16(b) << 8
		for range 8 {
			high := crc & 0x8000
			crc <<= 1
			if high != 0 {
				crc ^= 0x100b
			}
		}
	}
	return crc, true
}

func (p *Packet) InsertHeader(edit *HeaderInsert) bool {
	start := uint64(edit.Offset)
	if start+14 > uint64(len(edit.Arguments)) {
		return false
	}
	size := int(edit.Size)
	if size == 0 {
		size = HeaderInsertSize
		ether := binary.BigEndian.Uint16(edit.Arguments[start+12 : start+14])
		if ether == 0x8100 || ether == 0x88a8 {
			size = TaggedHeaderInsertSize
		} else if ether == 0x86dd {
			size = IPv6VXLANHeaderInsertSize
		}
	}
	if !ValidHeaderInsertSize(uint32(size)) || start+uint64(size) > uint64(len(edit.Arguments)) || p.MaxFrame < size || len(p.Frame) > p.MaxFrame-size {
		return false
	}
	entropy, ok := encapEntropy(p.Frame)
	if !ok {
		return false
	}
	// Bound execution to Ethernet/IPv6/UDP with VXLAN or plain Geneve, or
	// Ethernet[/one VLAN]/IPv4/UDP with VXLAN or
	// Ethernet Geneve (plain or one four-byte-data TLV). The STC
	// carries the header size; infer it only for existing direct API callers.
	// Keyed Ethernet[/one VLAN]/IPv4/GRE uses an explicit 42/46-byte ARG.
	var scratch [MaxHeaderInsertSize]byte
	header := scratch[:size]
	copy(header, edit.Arguments[start:start+uint64(size)])
	if size == GREHeaderInsertSize || size == GRETaggedHeaderInsertSize {
		ip := 14
		if size == GRETaggedHeaderInsertSize {
			typeID := binary.BigEndian.Uint16(header[12:14])
			if (typeID != 0x8100 && typeID != 0x88a8) || binary.BigEndian.Uint16(header[16:18]) != 0x800 {
				return false
			}
			ip = 18
		} else if binary.BigEndian.Uint16(header[12:14]) != 0x800 {
			return false
		}
		if header[ip] != 0x45 || header[ip+9] != 47 || binary.BigEndian.Uint16(header[ip+6:])&0xbfff != 0 || binary.BigEndian.Uint16(header[ip+20:]) != 0x2000 || binary.BigEndian.Uint16(header[ip+22:]) != 0x6558 || len(p.Frame)+size-ip > 65535 {
			return false
		}
		header[ip+1] &= 0xfc
		clear(header[ip+4 : ip+6])
		clear(header[ip+10 : ip+12])
		binary.BigEndian.PutUint16(header[ip+2:], uint16(len(p.Frame)+size-ip))
		binary.BigEndian.PutUint16(header[ip+10:], checksum(header[ip:ip+20], 0))
		p.prependHeader(header)
		return true
	}
	if size == IPv6VXLANHeaderInsertSize {
		if !prepareIPv6UDPTunnel(header, p.Frame, entropy) {
			return false
		}
	} else {
		ip := 14
		if size == TaggedHeaderInsertSize {
			ether := binary.BigEndian.Uint16(header[12:14])
			if (ether != 0x8100 && ether != 0x88a8) || binary.BigEndian.Uint16(header[16:18]) != 0x800 {
				return false
			}
			ip = 18
		} else if binary.BigEndian.Uint16(header[12:14]) != 0x800 {
			return false
		}
		vxlan := size-ip == 36 && header[ip+28] == 8 && allZero(header[ip+29:ip+32]) && header[ip+35] == 0
		geneve := binary.BigEndian.Uint16(header[ip+22:]) == 6081 && binary.BigEndian.Uint16(header[ip+30:]) == 0x6558 && header[ip+35] == 0
		if size == GeneveTLVHeaderInsertSize {
			// Exactly one eight-byte option, including four bytes of opaque data.
			// Critical-option presence must agree with the option's type bit.
			// This insertion action does not advertise receive TLV parsing support.
			geneve = geneve && header[ip+28] == 2 && header[ip+29] == (header[ip+38]&0x80)>>1 && header[ip+39] == 1
		} else {
			geneve = geneve && header[ip+28] == 0 && header[ip+29] == 0
		}
		if header[ip] != 0x45 || header[ip+9] != 17 || binary.BigEndian.Uint16(header[ip+6:])&0xbfff != 0 || (!vxlan && !geneve) || len(p.Frame)+size-ip > 65535 {
			return false
		}
		// DOCA overwrites lengths, entropy and checksums; tag bytes and the
		// entire inner packet remain exact. Outer IPv4 UDP checksum stays zero.
		header[ip+1] &= 0xfc
		clear(header[ip+4 : ip+6])
		clear(header[ip+10 : ip+12])
		binary.BigEndian.PutUint16(header[ip+2:], uint16(len(p.Frame)+size-ip))
		binary.BigEndian.PutUint16(header[ip+10:], checksum(header[ip:ip+20], 0))
		binary.BigEndian.PutUint16(header[ip+20:], entropy)
		binary.BigEndian.PutUint16(header[ip+24:], uint16(len(p.Frame)+size-ip-20))
		clear(header[ip+26 : ip+28])
	}
	p.prependHeader(header)
	return true
}

func (p *Packet) prependHeader(header []byte) {
	size := len(header)
	var result []byte
	if p.Owned && cap(p.Frame) >= len(p.Frame)+size {
		result = p.Frame[:len(p.Frame)+size]
	} else {
		result = p.acquire(len(p.Frame) + size)
	}
	copy(result[size:], p.Frame)
	copy(result, header)
	p.Frame, p.Owned = result, true
}

// A 70-byte Ethernet/IPv6/UDP ARG holds VXLAN or plain Ethernet Geneve.
// Extensions, outer tags, Geneve options and jumbograms are outside this shape.
func prepareIPv6UDPTunnel(header, inner []byte, entropy uint16) bool {
	vxlan := binary.BigEndian.Uint16(header[56:]) == 4789 && header[62] == 8 && allZero(header[63:66])
	geneve := binary.BigEndian.Uint16(header[56:]) == 6081 && header[62] == 0 && header[63] == 0 && binary.BigEndian.Uint16(header[64:]) == 0x6558
	if binary.BigEndian.Uint16(header[12:]) != 0x86dd || header[14]>>4 != 6 || header[20] != 17 ||
		(!vxlan && !geneve) || header[69] != 0 || len(inner)+16 > 65535 {
		return false
	}
	header[15] &= 0xcf // Clear outer ECN while preserving DSCP and flow label.
	n := uint16(len(inner) + 16)
	binary.BigEndian.PutUint16(header[18:], n)
	binary.BigEndian.PutUint16(header[54:], entropy)
	binary.BigEndian.PutUint16(header[58:], n)
	clear(header[60:62])
	var pseudo [56]byte
	copy(pseudo[:32], header[22:54])
	binary.BigEndian.PutUint32(pseudo[32:], uint32(n))
	pseudo[39] = 17
	copy(pseudo[40:], header[54:])
	c := checksum(inner, uint32(^checksum(pseudo[:], 0)))
	if c == 0 {
		c = 0xffff
	}
	binary.BigEndian.PutUint16(header[60:], c)
	return true
}
