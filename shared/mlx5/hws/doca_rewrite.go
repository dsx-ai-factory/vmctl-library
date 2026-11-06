// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: MIT
package hws

import (
	"encoding/binary"
	"github.com/nvidia-dev/vmctl/devices/docaflow"
)

// Decode mlx5 descriptors here; the shared executor only sees logical fields.
func InlinePacketSet(param []byte) ([8]byte, bool) {
	var op [8]byte
	if len(param) != 16 {
		return op, false
	}
	copy(op[:4], param[:4])
	f := binary.BigEndian.Uint16(op[:2]) & 0xfff
	return op, op[0]>>4 == 1 && (packetSetField(f) || f == 0x15 || f == 0x16) && validPatternOp(op) && allZero(param[8:])
}
func packetSetField(f uint16) bool {
	switch f {
	case 1, 2, 4, 5, 8, 9, 0xa, 0xb, 0xc:
		return true
	}
	return false
}
func patternHasRewriteActions(ops [][8]byte) bool {
	for _, op := range ops {
		if (op[0]>>4 == 1 || op[0]>>4 == 2) && packetSetField(binary.BigEndian.Uint16(op[:2])&0xfff) {
			return true
		}
	}
	return false
}

var docaFields = map[uint16]struct {
	field docaflow.Field
	match string
}{
	1: {docaflow.SourceMACUpper, "smac_47_16"}, 2: {docaflow.SourceMACLower, "smac_15_0"},
	4: {docaflow.DestinationMACUpper, "dmac_47_16"}, 5: {docaflow.DestinationMACLower, "dmac_15_0"},
	8: {docaflow.TCPSourcePort, "tcp_sport"}, 9: {docaflow.TCPDestinationPort, "tcp_dport"},
	0xb: {docaflow.UDPSourcePort, "udp_sport"}, 0xc: {docaflow.UDPDestinationPort, "udp_dport"},
	0xa: {docaflow.IPv4TTL, "ttl_hoplimit"}, 0x15: {docaflow.IPv4Source, ""}, 0x16: {docaflow.IPv4Destination, ""},
	0x11d: {docaflow.IPv4TotalLength, ""}, 0x4a: {docaflow.IPv4Protocol, ""}, 6: {docaflow.IPv4DSCP, ""}, 0x73: {docaflow.IPv4ECN, ""},
}

func (p *Packet) applyDOCARewrite(ops [][8]byte, args []byte, match *[512]byte) bool {
	editor := docaflow.Begin(p.Frame)
	next := *match
	for i, a := range ops {
		opcode := a[0] >> 4
		if opcode == 6 {
			continue
		}
		if !validPatternOp(a) {
			return false
		}
		id := binary.BigEndian.Uint16(a[:2]) & 0xfff
		length := a[3]
		if length == 0 {
			length = 32
		}
		mask := uint32(0xffffffff) >> (32 - length)
		shift := a[2]
		var value uint32
		if opcode == 1 || opcode == 2 {
			value = binary.BigEndian.Uint32(args[i*8+4:]) & mask
		} else {
			if reg := patternRegister(id); reg >= 0 {
				value = binary.BigEndian.Uint32(next[reg:])
			} else {
				var err error
				value, err = editor.Read(docaFields[id].field)
				if err != nil {
					return false
				}
			}
			value = (value >> shift) & mask
			id = binary.BigEndian.Uint16(a[4:6])
			shift = a[6]
		}
		if reg := patternRegister(id); reg >= 0 {
			old := binary.BigEndian.Uint32(next[reg:])
			binary.BigEndian.PutUint32(next[reg:], old & ^(mask<<shift) | value<<shift)
			continue
		}
		operation := docaflow.Set
		if opcode == 2 {
			operation = docaflow.Add
		}
		mapping := docaFields[id]
		updated, err := editor.Edit(docaflow.Action{Operation: operation, Field: mapping.field, Offset: shift, Length: length, Value: value})
		if err != nil {
			return false
		}
		switch id {
		case 0x15:
			binary.BigEndian.PutUint32(next[44:], updated)
		case 0x16:
			binary.BigEndian.PutUint32(next[60:], updated)
		default:
			set(next[:], "fte_match_set_lyr_2_4", mapping.match, uint64(updated))
		}
	}
	if p.Owned {
		p.Frame = editor.CommitOwned()
	} else {
		p.Frame = editor.Bytes()
	}
	p.Owned = true
	*match = next
	return true
}
