// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: Apache-2.0

package ethernet

import (
	"encoding/binary"

	wire "github.com/nvidia-dev/vmctl/devices/mlx5/shared/protocol"
)

func ValidRSSSelectors(ctx []byte) bool {
	outer := wire.Section(ctx, "tirc", "rx_hash_field_selector_outer")
	inner := wire.Section(ctx, "tirc", "rx_hash_field_selector_inner")
	for _, s := range [][]byte{outer, inner} {
		f := wire.Get(s, "rx_hash_field_select", "selected_fields")
		if f & ^uint64(31) != 0 || f&16 != 0 && (f&12 != 0 || wire.Get(s, "rx_hash_field_select", "l4_prot_type") != 0) {
			return false
		}
	}
	if wire.Get(inner, "rx_hash_field_select", "selected_fields") != 0 {
		return wire.Get(ctx, "tirc", "tunneled_offload_en") == 1 && wire.Get(outer, "rx_hash_field_select", "selected_fields") == 0
	}
	return true
}

func PacketMatch(frame []byte) [512]byte {
	match := PacketMatchOuter(frame)
	if VxlanEthernet(frame) != nil {
		_, _, udp, _, _ := BoundedIP(frame)
		// misc5 tunnel_header_0/1 preserve the complete validated VXLAN header.
		copy(match[400:408], frame[udp+8:udp+16])
		wire.Set(match[64:], "fte_match_set_misc", "vxlan_vni", uint64(binary.BigEndian.Uint32(frame[udp+12:])>>8))
	}
	if inner := VxlanInner(frame); inner != nil {
		parsed := PacketMatchOuter(inner) // Exactly one tunnel layer; no recursion.
		copy(match[128:192], parsed[:64])
		wire.Set(match[64:], "fte_match_set_misc", "inner_esp_spi", wire.Get(parsed[64:], "fte_match_set_misc", "outer_esp_spi"))
	}
	return match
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
	inner := VxlanEthernet(frame)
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
	const layout = "fte_match_set_lyr_2_4"
	wire.Set(match[:], layout, "dmac_47_16", uint64(binary.BigEndian.Uint32(frame[:4])))
	wire.Set(match[:], layout, "dmac_15_0", uint64(binary.BigEndian.Uint16(frame[4:6])))
	wire.Set(match[:], layout, "smac_47_16", uint64(binary.BigEndian.Uint32(frame[6:10])))
	wire.Set(match[:], layout, "smac_15_0", uint64(binary.BigEndian.Uint16(frame[10:12])))
	ether := binary.BigEndian.Uint16(frame[12:14])
	ip := 14
	if (ether == 0x8100 || ether == 0x88a8) && len(frame) >= 18 {
		name := "cvlan_tag"
		if ether == 0x88a8 {
			name = "svlan_tag"
		}
		wire.Set(match[:], layout, name, 1)
		tag := uint64(binary.BigEndian.Uint16(frame[14:16]))
		wire.Set(match[:], layout, "first_vid", tag&0xfff)
		wire.Set(match[:], layout, "first_cfi", tag>>12&1)
		wire.Set(match[:], layout, "first_prio", tag>>13)
		ether = binary.BigEndian.Uint16(frame[16:18])
		ip = 18
	}
	wire.Set(match[:], layout, "ethertype", uint64(ether))
	var protocol byte
	if ether == 0x800 && len(frame) >= ip+20 && frame[ip]>>4 == 4 {
		wire.Set(match[:], layout, "ip_version", 4)
		wire.Set(match[:], layout, "ttl_hoplimit", uint64(frame[ip+8]))
		protocol = frame[ip+9]
		wire.Set(match[:], layout, "ip_dscp", uint64(frame[ip+1]>>2))
		wire.Set(match[:], layout, "ip_ecn", uint64(frame[ip+1]&3))
		header := int(frame[ip]&15) * 4
		total := int(binary.BigEndian.Uint16(frame[ip+2:]))
		if header >= 20 && total >= header && total <= len(frame)-ip {
			copy(match[44:48], frame[ip+12:ip+16])
			copy(match[60:64], frame[ip+16:ip+20])
		}
		if binary.BigEndian.Uint16(frame[ip+6:ip+8])&0x3fff != 0 {
			wire.Set(match[:], layout, "frag", 1)
		}
	} else if ether == 0x86dd && len(frame) >= ip+40 && frame[ip]>>4 == 6 {
		wire.Set(match[:], layout, "ip_version", 6)
		wire.Set(match[:], layout, "ttl_hoplimit", uint64(frame[ip+7]))
		protocol = frame[ip+6]
		// Empty IPv6 payloads still have valid base addresses, including
		// the temporary NAT64 header before later actions restore its length.
		if int(binary.BigEndian.Uint16(frame[ip+4:])) <= len(frame)-ip-40 {
			copy(match[32:48], frame[ip+8:ip+24])
			copy(match[48:64], frame[ip+24:ip+40])
		}
		traffic := (frame[ip]&15)<<4 | frame[ip+1]>>4
		wire.Set(match[:], layout, "ip_dscp", uint64(traffic>>2))
		wire.Set(match[:], layout, "ip_ecn", uint64(traffic&3))
	}
	wire.Set(match[:], layout, "ip_protocol", uint64(protocol))
	// Transport fields require a complete, unfragmented IP datagram and a
	// valid direct TCP/UDP header. Ethernet padding is never a port source.
	_, end, l4, transport, valid := BoundedIP(frame)
	if valid && ValidTransportHeader(frame, l4, end, transport) {
		prefix := "tcp"
		if transport == 17 {
			prefix = "udp"
		}
		wire.Set(match[:], layout, prefix+"_sport", uint64(binary.BigEndian.Uint16(frame[l4:])))
		wire.Set(match[:], layout, prefix+"_dport", uint64(binary.BigEndian.Uint16(frame[l4+2:])))
		if transport == 6 {
			wire.Set(match[:], layout, "tcp_flags", uint64(binary.BigEndian.Uint16(frame[l4+12:])&0x1ff))
			wire.Set(match[256:], "fte_match_set_misc3", "outer_tcp_seq_num", uint64(binary.BigEndian.Uint32(frame[l4+4:l4+8])))
		}
	}
	// The shared TCP/ICMP selector starts with ICMP type and code. Require
	// the complete base ICMP header within IP bounds, never Ethernet padding.
	if valid && end-l4 >= 8 {
		prefix := ""
		if ether == 0x800 && transport == 1 {
			prefix = "icmp"
		} else if ether == 0x86dd && transport == 58 {
			prefix = "icmpv6"
		}
		if prefix != "" {
			wire.Set(match[256:], "fte_match_set_misc3", prefix+"_type", uint64(frame[l4]))
			wire.Set(match[256:], "fte_match_set_misc3", prefix+"_code", uint64(frame[l4+1]))
		}
	}
	// AH/ESP SPI is parser-owned misc state. Honor IP and security-header
	// bounds independently of the legacy transport parser; padding is not IP.
	if spi, ok := OuterIPSecSPI(frame, ip, ether); ok {
		wire.Set(match[64:], "fte_match_set_misc", "outer_esp_spi", uint64(spi))
	}
	return match
}

func RssHash(tir []byte, match [512]byte) uint32 {
	selector := wire.Section(tir, "tirc", "rx_hash_field_selector_outer")
	inner := wire.Section(tir, "tirc", "rx_hash_field_selector_inner")
	if wire.Get(inner, "rx_hash_field_select", "selected_fields") != 0 {
		selector = inner
		copy(match[:64], match[128:192])
		wire.Set(match[64:], "fte_match_set_misc", "outer_esp_spi", wire.Get(match[64:], "fte_match_set_misc", "inner_esp_spi"))
	}
	fields := wire.Get(selector, "rx_hash_field_select", "selected_fields")
	tuple := make([]byte, 0, 36)
	ip6 := wire.Get(selector, "rx_hash_field_select", "l3_prot_type") != 0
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
	if wire.Get(selector, "rx_hash_field_select", "l4_prot_type") != 0 {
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
		binary.BigEndian.PutUint32(spi[:], wire.Get32(match[64:], "fte_match_set_misc", "outer_esp_spi"))
		tuple = append(tuple, spi[:]...)
	}
	key := wire.Section(tir, "tirc", "rx_hash_toeplitz_key")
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
