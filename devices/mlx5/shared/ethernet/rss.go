// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package ethernet

import (
	"encoding/binary"

	wire "github.com/NVIDIA/vmctl/devices/mlx5/shared/protocol"
)

func ValidRSSSelectors(ctx []byte) bool {
	outer := wire.SectionField(ctx, rssTirRxHashFieldSelectorOuter)
	inner := wire.SectionField(ctx, rssTirRxHashFieldSelectorInner)
	for _, s := range [][]byte{outer, inner} {
		f := wire.GetField(s, rssSelectorSelectedFields)
		if f & ^uint64(31) != 0 || f&16 != 0 && (f&12 != 0 || wire.GetField(s, rssSelectorL4ProtType) != 0) {
			return false
		}
	}
	if wire.GetField(inner, rssSelectorSelectedFields) != 0 {
		return wire.GetField(ctx, rssTirTunneledOffloadEn) == 1 && wire.GetField(outer, rssSelectorSelectedFields) == 0
	}
	return true
}

func PacketMatch(frame []byte) [512]byte {
	match := PacketMatchOuter(frame)
	gre := GREEthernet(frame)
	if gre != nil {
		_, _, at, _, _ := BoundedIP(frame)
		// HWS canonical GRE layout reserves DW1 for the optional checksum;
		// the key is always exposed in tunnel_header_2, even without checksum.
		copy(match[400:404], frame[at:at+4])
		wire.SetField(match[64:], parserMiscGreProtocol, 0x6558)
		if frame[at]&0x20 != 0 {
			copy(match[408:412], frame[at+4:at+8])
			wire.SetField(match[64:], parserMiscGreKPresent, 1)
			key := binary.BigEndian.Uint32(frame[at+4:])
			wire.SetField(match[64:], parserMiscGreKey, uint64(key))
		}
	} else if TunnelEthernet(frame) != nil {
		_, _, udp, _, _ := BoundedIP(frame)
		copy(match[400:408], frame[udp+8:udp+16])
		if VxlanEthernet(frame) != nil {
			wire.SetField(match[64:], parserMiscVxlanVni, uint64(binary.BigEndian.Uint32(frame[udp+12:])>>8))
		}
	}
	inner := validatedInnerIP(TunnelEthernet(frame))
	// ARP has no inner IP tuple, but its complete Ethernet header can match
	// GRE bridge rules. Keep malformed IP from exposing a guessed inner tuple.
	if inner == nil && gre != nil && len(gre) >= 42 && binary.BigEndian.Uint16(gre[12:]) == 0x806 {
		arp := gre[14:]
		if binary.BigEndian.Uint16(arp) == 1 && binary.BigEndian.Uint16(arp[2:]) == 0x800 && arp[4] == 6 && arp[5] == 4 && (binary.BigEndian.Uint16(arp[6:]) == 1 || binary.BigEndian.Uint16(arp[6:]) == 2) {
			inner = gre
		}
	}
	if inner != nil {
		parsed := PacketMatchOuter(inner)
		copy(match[128:192], parsed[:64])
		wire.SetField(match[64:], parserMiscInnerEspSpi, wire.GetField(parsed[64:], parserMiscOuterEspSpi))
	}
	return match
}

// GREEthernet bounds GREv0 transparent Ethernet with an optional key. Routing,
// checksum, sequence, version and reserved bits remain unsupported. The inner
// packet is opaque; consumers separately validate any inner IP tuple.
func GREEthernet(frame []byte) []byte {
	_, end, at, proto, ok := BoundedIP(frame)
	if !ok || proto != 47 || end-at < 4 {
		return nil
	}
	flags := binary.BigEndian.Uint16(frame[at:])
	header := 4
	if flags&0x2000 != 0 {
		header += 4
	}
	if flags&^uint16(0x2000) != 0 || binary.BigEndian.Uint16(frame[at+2:]) != 0x6558 || end-at < header+14 {
		return nil
	}
	inner := frame[at+header : end]
	ether := binary.BigEndian.Uint16(inner[12:])
	if ether == 0x8100 || ether == 0x88a8 {
		if len(inner) < 18 {
			return nil
		}
		ether = binary.BigEndian.Uint16(inner[16:])
		if ether == 0x8100 || ether == 0x88a8 {
			return nil
		}
	}
	return inner
}

func BoundedIP(frame []byte) (ip, end, l4 int, proto byte, ok bool) {
	if len(frame) < 14 {
		return
	}
	ip = 14
	ether := binary.BigEndian.Uint16(frame[12:])
	if ether == 0x8100 || ether == 0x88a8 {
		if len(frame) < 18 {
			return
		}
		ip = 18
		ether = binary.BigEndian.Uint16(frame[16:])
	}
	switch ether {
	case 0x800:
		if len(frame) < ip+20 || frame[ip]>>4 != 4 {
			return
		}
		h := int(frame[ip]&15) * 4
		n := int(binary.BigEndian.Uint16(frame[ip+2:]))
		if h < 20 || n < h || n > len(frame)-ip || binary.BigEndian.Uint16(frame[ip+6:])&0x3fff != 0 {
			return
		}
		end, l4, proto = ip+n, ip+h, frame[ip+9]
	case 0x86dd:
		if len(frame) < ip+40 || frame[ip]>>4 != 6 {
			return
		}
		n := int(binary.BigEndian.Uint16(frame[ip+4:]))
		if n == 0 || n > len(frame)-ip-40 {
			return
		}
		end, l4, proto = ip+40+n, ip+40, frame[ip+6]
	default:
		return
	}
	ok = true
	return
}

// VxlanEthernet returns one complete inner Ethernet frame from the bounded
// standard UDP/4789 VXLAN form. Payload protocol is opaque (including ARP).
// RSS performs its additional inner-IP/transport checks in VxlanInner.
func VxlanEthernet(frame []byte) []byte {
	_, end, udp, proto, ok := BoundedIP(frame)
	if !ok || proto != 17 || end-udp < 16 || binary.BigEndian.Uint16(frame[udp+2:]) != 4789 {
		return nil
	}
	n := int(binary.BigEndian.Uint16(frame[udp+4:]))
	if n < 16 || n > end-udp {
		return nil
	}
	vx := frame[udp+8 : udp+16]
	if vx[0] != 8 || !zero(vx[1:4]) || vx[7] != 0 {
		return nil
	}
	inner := frame[udp+16 : udp+n]
	if len(inner) < 14 {
		return nil
	}
	for at := 12; ; at += 4 {
		kind := binary.BigEndian.Uint16(inner[at : at+2])
		if kind != 0x8100 && kind != 0x88a8 {
			break
		}
		if len(inner) < at+6 {
			return nil
		}
	}
	return inner
}

func VxlanInner(frame []byte) []byte {
	return validatedInnerIP(VxlanEthernet(frame))
}

// TunnelEthernet recognizes bounded VXLAN, option-free Geneve and GREv0
// Ethernet forms. Unsupported options never expose a guessed inner offset.
func TunnelEthernet(frame []byte) []byte {
	if inner := GREEthernet(frame); inner != nil {
		return inner
	}
	if inner := VxlanEthernet(frame); inner != nil {
		return inner
	}
	_, end, udp, proto, ok := BoundedIP(frame)
	if !ok || proto != 17 || end-udp < 16 || binary.BigEndian.Uint16(frame[udp+2:]) != 6081 {
		return nil
	}
	n := int(binary.BigEndian.Uint16(frame[udp+4:]))
	if n < 30 || n > end-udp {
		return nil
	}
	h := frame[udp+8 : udp+16]
	if h[0] != 0 || h[1] != 0 || binary.BigEndian.Uint16(h[2:]) != 0x6558 || h[7] != 0 {
		return nil
	}
	inner := frame[udp+16 : udp+n]
	for at := 12; ; at += 4 {
		kind := binary.BigEndian.Uint16(inner[at : at+2])
		if kind != 0x8100 && kind != 0x88a8 {
			return inner
		}
		if len(inner) < at+6 {
			return nil
		}
	}
}

func validatedInnerIP(inner []byte) []byte {
	innerIP, innerEnd, l4, p, valid := BoundedIP(inner)
	if !valid {
		return nil
	}
	switch p {
	case 6:
		if innerEnd-l4 < 20 {
			return nil
		}
		h := int(inner[l4+12]>>4) * 4
		if h < 20 || h > innerEnd-l4 {
			return nil
		}
	case 17:
		if innerEnd-l4 < 8 {
			return nil
		}
		n := int(binary.BigEndian.Uint16(inner[l4+4:]))
		if n < 8 || n > innerEnd-l4 {
			return nil
		}
	case 1, 58:
		if innerEnd-l4 < 8 || p == 1 && inner[innerIP]>>4 != 4 || p == 58 && inner[innerIP]>>4 != 6 {
			return nil
		}
	case 50, 51:
		// The shared SPI parser validates the security header; malformed
		// headers have no inner tuple, rather than reading Ethernet padding.
		ip := 14
		ether := binary.BigEndian.Uint16(inner[12:])
		if ether == 0x8100 || ether == 0x88a8 {
			ip = 18
			ether = binary.BigEndian.Uint16(inner[16:])
		}
		if _, valid := OuterIPSecSPI(inner[:innerEnd], ip, ether); !valid {
			return nil
		}
	default:
		return nil
	}
	return inner[:innerEnd]
}

func ValidTransportHeader(frame []byte, l4, end int, protocol byte) bool {
	switch protocol {
	case 6:
		if end-l4 < 20 {
			return false
		}
		n := int(frame[l4+12]>>4) * 4
		return n >= 20 && n <= end-l4
	case 17:
		if end-l4 < 8 {
			return false
		}
		n := int(binary.BigEndian.Uint16(frame[l4+4:]))
		return n >= 8 && n <= end-l4
	}
	return false
}

func OuterIPSecSPI(frame []byte, ip int, ether uint16) (uint32, bool) {
	var start, end int
	var protocol byte
	switch ether {
	case 0x800:
		if len(frame) < ip+20 || frame[ip]>>4 != 4 {
			return 0, false
		}
		header := int(frame[ip]&15) * 4
		length := int(binary.BigEndian.Uint16(frame[ip+2:]))
		if header < 20 || length < header || length > len(frame)-ip || binary.BigEndian.Uint16(frame[ip+6:])&0x3fff != 0 {
			return 0, false
		}
		start, end, protocol = ip+header, ip+length, frame[ip+9]
	case 0x86dd:
		if len(frame) < ip+40 || frame[ip]>>4 != 6 {
			return 0, false
		}
		length := int(binary.BigEndian.Uint16(frame[ip+4:]))
		if length == 0 || length > len(frame)-ip-40 {
			return 0, false
		}
		start, end, protocol = ip+40, ip+40+length, frame[ip+6]
	default:
		return 0, false
	}
	switch protocol {
	case 50: // RFC4303 fixed ESP header: SPI, sequence number.
		if end-start < 8 {
			return 0, false
		}
		return binary.BigEndian.Uint32(frame[start:]), true
	case 51: // RFC4302: next header, payload length, reserved, SPI, sequence.
		if end-start < 12 {
			return 0, false
		}
		length := (int(frame[start+1]) + 2) * 4
		if length < 12 || length > end-start {
			return 0, false
		}
		return binary.BigEndian.Uint32(frame[start+4:]), true
	default:
		return 0, false
	}
}

func PacketMatchOuter(frame []byte) [512]byte {
	var match [512]byte
	if len(frame) < 14 {
		return match
	}
	wire.SetField(match[:], parserL2Dmac4716, uint64(binary.BigEndian.Uint32(frame[:4])))
	wire.SetField(match[:], parserL2Dmac150, uint64(binary.BigEndian.Uint16(frame[4:6])))
	wire.SetField(match[:], parserL2Smac4716, uint64(binary.BigEndian.Uint32(frame[6:10])))
	wire.SetField(match[:], parserL2Smac150, uint64(binary.BigEndian.Uint16(frame[10:12])))
	ether := binary.BigEndian.Uint16(frame[12:14])
	ip := 14
	if (ether == 0x8100 || ether == 0x88a8) && len(frame) >= 18 {
		vlanField := parserL2CvlanTag
		if ether == 0x88a8 {
			vlanField = parserL2SvlanTag
		}
		wire.SetField(match[:], vlanField, 1)
		tag := uint64(binary.BigEndian.Uint16(frame[14:16]))
		wire.SetField(match[:], parserL2FirstVid, tag&0xfff)
		wire.SetField(match[:], parserL2FirstCfi, tag>>12&1)
		wire.SetField(match[:], parserL2FirstPrio, tag>>13)
		ether = binary.BigEndian.Uint16(frame[16:18])
		ip = 18
	}
	wire.SetField(match[:], parserL2Ethertype, uint64(ether))
	var protocol byte
	if ether == 0x800 && len(frame) >= ip+20 && frame[ip]>>4 == 4 {
		wire.SetField(match[:], parserL2IpVersion, 4)
		wire.SetField(match[:], parserL2TtlHoplimit, uint64(frame[ip+8]))
		protocol = frame[ip+9]
		wire.SetField(match[:], parserL2IpDscp, uint64(frame[ip+1]>>2))
		wire.SetField(match[:], parserL2IpEcn, uint64(frame[ip+1]&3))
		header := int(frame[ip]&15) * 4
		total := int(binary.BigEndian.Uint16(frame[ip+2:]))
		if header >= 20 && total >= header && total <= len(frame)-ip {
			copy(match[44:48], frame[ip+12:ip+16])
			copy(match[60:64], frame[ip+16:ip+20])
		}
		if binary.BigEndian.Uint16(frame[ip+6:ip+8])&0x3fff != 0 {
			wire.SetField(match[:], parserL2Frag, 1)
		}
	} else if ether == 0x86dd && len(frame) >= ip+40 && frame[ip]>>4 == 6 {
		wire.SetField(match[:], parserL2IpVersion, 6)
		wire.SetField(match[:], parserL2TtlHoplimit, uint64(frame[ip+7]))
		protocol = frame[ip+6]
		// Empty IPv6 payloads still have valid base addresses, including
		// the temporary NAT64 header before later actions restore its length.
		if int(binary.BigEndian.Uint16(frame[ip+4:])) <= len(frame)-ip-40 {
			copy(match[32:48], frame[ip+8:ip+24])
			copy(match[48:64], frame[ip+24:ip+40])
		}
		traffic := (frame[ip]&15)<<4 | frame[ip+1]>>4
		wire.SetField(match[:], parserL2IpDscp, uint64(traffic>>2))
		wire.SetField(match[:], parserL2IpEcn, uint64(traffic&3))
	}
	wire.SetField(match[:], parserL2IpProtocol, uint64(protocol))
	// Transport fields require a complete, unfragmented IP datagram and a
	// valid direct TCP/UDP header. Ethernet padding is never a port source.
	_, end, l4, transport, valid := BoundedIP(frame)
	if valid && ValidTransportHeader(frame, l4, end, transport) {
		sport, dport := parserL2TcpSport, parserL2TcpDport
		if transport == 17 {
			sport, dport = parserL2UdpSport, parserL2UdpDport
		}
		wire.SetField(match[:], sport, uint64(binary.BigEndian.Uint16(frame[l4:])))
		wire.SetField(match[:], dport, uint64(binary.BigEndian.Uint16(frame[l4+2:])))
		if transport == 6 {
			wire.SetField(match[:], parserL2TcpFlags, uint64(binary.BigEndian.Uint16(frame[l4+12:])&0x1ff))
			wire.SetField(match[256:], parserMisc3OuterTcpSeqNum, uint64(binary.BigEndian.Uint32(frame[l4+4:l4+8])))
		}
	}
	// The shared TCP/ICMP selector starts with ICMP type and code. Require
	// the complete base ICMP header within IP bounds, never Ethernet padding.
	if valid && end-l4 >= 8 {
		var typeField, codeField wire.Field
		if ether == 0x800 && transport == 1 {
			typeField, codeField = parserMisc3IcmpType, parserMisc3IcmpCode
		} else if ether == 0x86dd && transport == 58 {
			typeField, codeField = parserMisc3Icmpv6Type, parserMisc3Icmpv6Code
		}
		if typeField.Width != 0 {
			wire.SetField(match[256:], typeField, uint64(frame[l4]))
			wire.SetField(match[256:], codeField, uint64(frame[l4+1]))
		}
	}
	// AH/ESP SPI is parser-owned misc state. Honor IP and security-header
	// bounds independently of the legacy transport parser; padding is not IP.
	if spi, ok := OuterIPSecSPI(frame, ip, ether); ok {
		wire.SetField(match[64:], parserMiscOuterEspSpi, uint64(spi))
	}
	return match
}

func RssHash(tir []byte, match [512]byte) uint32 {
	selector := wire.SectionField(tir, rssTirRxHashFieldSelectorOuter)
	inner := wire.SectionField(tir, rssTirRxHashFieldSelectorInner)
	if wire.GetField(inner, rssSelectorSelectedFields) != 0 {
		selector = inner
		copy(match[:64], match[128:192])
		wire.SetField(match[64:], parserMiscOuterEspSpi, wire.GetField(match[64:], parserMiscInnerEspSpi))
	}
	fields := wire.GetField(selector, rssSelectorSelectedFields)
	tuple := make([]byte, 0, 36)
	ip6 := wire.GetField(selector, rssSelectorL3ProtType) != 0
	if fields&1 != 0 {
		if ip6 {
			tuple = append(tuple, match[32:48]...)
		} else {
			tuple = append(tuple, match[44:48]...)
		}
	}
	if fields&2 != 0 {
		if ip6 {
			tuple = append(tuple, match[48:64]...)
		} else {
			tuple = append(tuple, match[60:64]...)
		}
	}
	offset := 20
	if wire.GetField(selector, rssSelectorL4ProtType) != 0 {
		offset = 28
	}
	if fields&4 != 0 {
		tuple = append(tuple, match[offset:offset+2]...)
	}
	if fields&8 != 0 {
		tuple = append(tuple, match[offset+2:offset+4]...)
	}
	if fields&16 != 0 {
		var spi [4]byte
		binary.BigEndian.PutUint32(spi[:], wire.Get32Field(match[64:], parserMiscOuterEspSpi))
		tuple = append(tuple, spi[:]...)
	}
	key := wire.SectionField(tir, rssTirRxHashToeplitzKey)
	if len(tuple)*8+32 > len(key)*8 {
		return 0 // Unsupported overlong tuple; owned TIR validation rejects it.
	}
	window := binary.BigEndian.Uint32(key[:4])
	var hash uint32
	for bit := 0; bit < len(tuple)*8; bit++ {
		if tuple[bit/8]&(1<<uint(7-bit%8)) != 0 {
			hash ^= window
		}
		next := bit + 32
		window = window<<1 | uint32((key[next/8]>>uint(7-next%8))&1)
	}
	return hash
}
func zero(b []byte) bool {
	for _, v := range b {
		if v != 0 {
			return false
		}
	}
	return true
}
