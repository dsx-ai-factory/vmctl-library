// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

package model

import (
	"encoding/binary"
	"fmt"

	"github.com/nvidia-dev/vmctl/devices/flowactions"
	"github.com/nvidia-dev/vmctl/internal/diagnostic"
)

// Route newly supported MAC, TTL, and port edits to the shared executor. Existing
// structural and metadata sequences retain their original packet-path behavior.
func patternHasRoutingActions(ops [][8]byte) bool {
	for _, op := range ops {
		if (op[0]>>4 == 1 || op[0]>>4 == 2) && packetSetField(binary.BigEndian.Uint16(op[:2])&0xfff) {
			return !patternHasMetadataCopy(ops) && !patternHasReverseCopyBack(ops) &&
				!patternHasReverseSave(ops) && !patternHasCopyBack(ops) &&
				!patternHasProtocolCopy(ops) && !patternHasStructure(ops)
		}
	}
	return false
}

func (p *flowPacket) applyRoutingPattern(edit *patternEdit, match *[512]byte) error {
	// Snapshot operands and packet state: malformed/unsupported packet shapes
	// cannot publish partial bytes or metadata. One model event owns this snapshot.
	ops := edit.pattern.pattern
	start := int(edit.offset)
	end := start + len(ops)*8
	if start < 0 || end > len(edit.argument.argData) {
		return &diagnostic.Error{Code: diagnostic.CodeInvalidInput, Summary: "mlx5 pattern arguments are out of bounds", Fields: []diagnostic.Field{{Label: "argument offset", Value: fmt.Sprint(start)}, {Label: "required bytes", Value: fmt.Sprint(len(ops) * 8)}, {Label: "available bytes", Value: fmt.Sprint(len(edit.argument.argData))}}}
	}
	args := append([]byte(nil), edit.argument.argData[start:end]...)
	editor := flowactions.New(p.frame)
	next := *match
	for i, a := range ops {
		opcode := a[0] >> 4
		if opcode == 6 {
			continue
		}
		field := binary.BigEndian.Uint16(a[:2]) & 0xfff
		length := a[3]
		if length == 0 {
			length = 32
		}
		mask := uint32(0xffffffff) >> (32 - length)
		var value uint32
		if opcode == 1 || opcode == 2 {
			value = binary.BigEndian.Uint32(args[i*8+4:i*8+8]) & mask
		} else {
			if reg := patternRegister(field); reg >= 0 {
				value = binary.BigEndian.Uint32(next[reg : reg+4])
			} else {
				var err error
				value, err = editor.Read(patternPacketFields[field].field)
				if err != nil {
					return err
				}
			}
			value = (value >> a[2]) & mask
			field = binary.BigEndian.Uint16(a[4:6])
		}
		shift := a[2]
		if opcode == 3 {
			shift = a[6]
		}
		if reg := patternRegister(field); reg >= 0 {
			old := binary.BigEndian.Uint32(next[reg : reg+4])
			binary.BigEndian.PutUint32(next[reg:reg+4], old & ^(mask<<shift) | value<<shift)
			continue
		}
		mapping := patternPacketFields[field]
		operation := flowactions.Set
		if opcode == 2 {
			operation = flowactions.Add
		}
		updated, err := editor.Edit(flowactions.Action{Operation: operation, Field: mapping.field, Offset: shift, Length: length, Value: value})
		if err != nil {
			return err
		}
		// Update only the addressed parsed field; IGNORE reparse must preserve
		// unrelated match state and metadata across a sequence of actions.
		if field == 0x15 {
			binary.BigEndian.PutUint32(next[44:48], updated)
		} else if field == 0x16 {
			binary.BigEndian.PutUint32(next[60:64], updated)
		} else {
			set(next[:], "fte_match_set_lyr_2_4", mapping.match, uint64(updated))
		}
	}
	p.frame, p.owned = editor.Bytes(), true
	*match = next
	return nil
}

// PRM decoding and parsed-match offsets belong to the mlx5 model. The
// shared executor sees only logical header fields and never firmware IDs.
var patternPacketFields = map[uint16]struct {
	field flowactions.Field
	match string
}{
	1:     {flowactions.SourceMACUpper, "smac_47_16"},
	2:     {flowactions.SourceMACLower, "smac_15_0"},
	4:     {flowactions.DestinationMACUpper, "dmac_47_16"},
	5:     {flowactions.DestinationMACLower, "dmac_15_0"},
	8:     {flowactions.TCPSourcePort, "tcp_sport"},
	9:     {flowactions.TCPDestinationPort, "tcp_dport"},
	0xb:   {flowactions.UDPSourcePort, "udp_sport"},
	0xc:   {flowactions.UDPDestinationPort, "udp_dport"},
	0xa:   {flowactions.IPv4TTL, "ttl_hoplimit"},
	0x15:  {flowactions.IPv4Source, ""},
	0x16:  {flowactions.IPv4Destination, ""},
	0x11d: {flowactions.IPv4TotalLength, ""},
	0x4a:  {flowactions.IPv4Protocol, ""},
	6:     {flowactions.IPv4DSCP, ""},
	0x73:  {flowactions.IPv4ECN, ""},
}

// Field numbers from mlx5 PRM / DPDK mlx5_prm.h. This intentionally excludes
// structural fields, inner headers, and protocol conversion.
func packetSetField(field uint16) bool {
	switch field {
	case 1, 2, 4, 5, 8, 9, 0xa, 0xb, 0xc:
		return true
	}
	return false
}
