// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: Apache-2.0

package hws

import (
	"bytes"
	"encoding/binary"

	"github.com/nvidia-dev/vmctl/devices/mlx5/shared/ethernet"
)

// DecapVXLAN removes one validated outer tunnel and copies only its declared
// inner Ethernet frame. Invalid bounds/flags/fragmentation leave state intact.
func (p *Packet) DecapVXLAN(reparse bool, match *[512]byte) bool {
	if len(p.Frame) > p.MaxFrame || p.MaxFrame < 14 {
		return false
	}
	inner := ethernet.VxlanEthernet(p.Frame)
	if inner == nil {
		return false
	}
	frame := p.acquire(len(inner))
	copy(frame, inner)
	p.Frame, p.Owned = frame, true
	if reparse {
		return p.Refresh(match)
	}
	return true
}

// PushVLAN is the inline HEADER_INSERT form at packet-start + 12 bytes.
// Its runtime word is TPID/TCI in network byte order, rather than an ARG ID.
func (p *Packet) PushVLAN(header uint32, reparse bool, match *[512]byte) bool {
	if header == 0 {
		return false
	}
	frame, ok := ethernet.EditVLAN(p.Frame, false, header, p.MaxFrame)
	if !ok {
		return false
	}
	p.Frame, p.Owned = frame, true
	if reparse {
		return p.Refresh(match)
	}
	return true
}

// PopVLAN implements the bounded first-VLAN REMOVE_WORDS forms (one or two
// tags). Validate the whole edit before allocating or changing packet bytes.
// Ignore preserves the existing parser view; Always reparses after the edit.
func (p *Packet) PopVLAN(tags byte, reparse bool, match *[512]byte) bool {
	if tags != 1 && tags != 2 || len(p.Frame) < 14+4*int(tags) || len(p.Frame) > p.MaxFrame {
		return false
	}
	for i := 0; i < int(tags); i++ {
		tpid := binary.BigEndian.Uint16(p.Frame[12+4*i : 14+4*i])
		if tpid != 0x8100 && tpid != 0x88a8 {
			return false
		}
	}
	n := 4 * int(tags)
	frame := p.acquire(len(p.Frame) - n)
	copy(frame, p.Frame[:12])
	copy(frame[12:], p.Frame[12+n:])
	p.Frame, p.Owned = frame, true
	if reparse {
		return p.Refresh(match)
	}
	return true
}

func (p *Packet) SetEtherType(edit EtherTypeEdit, match *[512]byte) bool {
	if len(p.Frame) < 14 {
		return false
	}
	if !p.Parsed {
		if !p.locateEtherType() {
			return false
		}
		p.Parsed = true
	}
	if !p.Owned {
		p.Frame = bytes.Clone(p.Frame)
		p.Owned = true
	}
	binary.BigEndian.PutUint16(p.Frame[p.EtherTypeAt:p.EtherTypeAt+2], edit.Value)
	if edit.Reparse {
		return p.Refresh(match)
	}
	return true
}

// Keep the parser's field location until a reparse. A structural SET followed
// by IGNORE must not silently change where a later SET addresses that field.
func (p *Packet) locateEtherType() bool {
	if len(p.Frame) < 14 {
		return false
	}
	p.EtherTypeAt = 12
	if ether := binary.BigEndian.Uint16(p.Frame[12:14]); ether == 0x8100 || ether == 0x88a8 {
		if len(p.Frame) < 18 {
			return false
		}
		p.EtherTypeAt = 16
	}
	return true
}

// Refresh reparses packet headers only; ingress metadata belongs to the
// packet's switch identity and survives every static or dynamic reparse.
func (p *Packet) Refresh(match *[512]byte) bool {
	if !p.locateEtherType() {
		return false
	}
	p.Parsed = true
	parsed := packetMatch(p.Frame)
	copy(match[:64], parsed[:64])
	copy(match[128:192], parsed[128:192])
	copy(match[400:408], parsed[400:408])
	set(match[64:], "fte_match_set_misc", "vxlan_vni", get(parsed[64:], "fte_match_set_misc", "vxlan_vni"))
	for _, name := range []string{"outer_tcp_seq_num", "icmp_type", "icmp_code", "icmpv6_type", "icmpv6_code"} {
		set(match[256:], "fte_match_set_misc3", name, get(parsed[256:], "fte_match_set_misc3", name))
	}
	set(match[64:], "fte_match_set_misc", "inner_esp_spi", get(parsed[64:], "fte_match_set_misc", "inner_esp_spi"))
	set(match[64:], "fte_match_set_misc", "outer_esp_spi", get(parsed[64:], "fte_match_set_misc", "outer_esp_spi"))
	return true
}
